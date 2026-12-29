package faceindex

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"io/fs"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testfakes"
)

// FakeScanStore lists Images until they are saved.
type FakeScanStore struct {
	Images []storage.ImageFile
	Saved  map[string][]face.Face
}

func (f *FakeScanStore) ImagesWithoutFaceScan(context.Context) ([]storage.ImageFile, error) {
	var waiting []storage.ImageFile
	for _, file := range f.Images {
		if _, saved := f.Saved[file.SHA256]; !saved {
			waiting = append(waiting, file)
		}
	}
	return waiting, nil
}

func (f *FakeScanStore) SaveFaces(_ context.Context, sha256, _ string, faces []face.Face) error {
	f.Saved[sha256] = faces
	return nil
}

func photo(t *testing.T, shade byte) []byte {
	t.Helper()
	picture := image.NewGray(image.Rect(0, 0, 4, 4))
	picture.Pix[0] = shade
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

// album is a scanner's world: photos on disk, ingested, and a finder.
type album struct {
	store  *FakeScanStore
	files  fstest.MapFS
	finder *testfakes.FakeFaceFinder
	loads  int
}

func newAlbum() *album {
	return &album{store: &FakeScanStore{Saved: map[string][]face.Face{}}, files: fstest.MapFS{},
		finder: &testfakes.FakeFaceFinder{ByShade: map[uint8][]face.Face{1: {testfakes.FaceToward(1)}, 2: {testfakes.FaceToward(1), testfakes.FaceToward(0)}}}}
}

// add stores a photo and returns its hash.
func (a *album) add(name string, raw []byte) string {
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	a.files[rootfs.Name("/photos/"+name)] = &fstest.MapFile{Data: raw}
	a.store.Images = append(a.store.Images, storage.ImageFile{SHA256: hash, Path: "/photos/" + name})
	return hash
}

func (a *album) scan(ctx context.Context, files fs.FS, maxPerRun int) (Tally, error) {
	load := func() (Finder, error) { a.loads++; return a.finder, nil }
	settings := Settings{Model: "yunet+sface", MaxBytes: 1 << 20, MaxPerRun: maxPerRun}
	return NewScanner(a.store, files, load, settings, slog.New(slog.DiscardHandler)).Scan(ctx, func(Tally, int) {})
}

func TestScanKeepsTheFacesOfEachPhoto(t *testing.T) {
	photos := newAlbum()
	one, two := photos.add("one.png", photo(t, 1)), photos.add("two.png", photo(t, 2))
	tally, err := photos.scan(context.Background(), photos.files, 10)
	if err != nil || tally != (Tally{Searched: 2, Faces: 3}) || photos.loads != 1 {
		t.Fatalf("tally %+v, %d loads, err %v", tally, photos.loads, err)
	}
	if len(photos.store.Saved[one]) != 1 || len(photos.store.Saved[two]) != 2 {
		t.Errorf("saved = %v", photos.store.Saved)
	}
}

func TestScanLeavesTheRestForTheNextRun(t *testing.T) {
	photos := newAlbum()
	photos.add("one.png", photo(t, 1))
	photos.add("two.png", photo(t, 2))
	if tally, err := photos.scan(context.Background(), photos.files, 1); err != nil || tally.Searched != 1 || tally.Pending != 1 {
		t.Fatalf("first run: %+v, %v", tally, err)
	}
	if tally, err := photos.scan(context.Background(), photos.files, 1); err != nil || tally.Searched != 1 || tally.Pending != 0 {
		t.Fatalf("second run: %+v, %v", tally, err)
	}
	if tally, err := photos.scan(context.Background(), photos.files, 1); err != nil || tally != (Tally{}) || photos.loads != 2 {
		t.Fatalf("third run: %+v, %v, %d loads: nothing to search needs no model", tally, err, photos.loads)
	}
}

func TestScanSkipsAPhotoThatIsNotTheOneIngested(t *testing.T) {
	photos := newAlbum()
	replaced := photos.add("one.png", photo(t, 1))
	photos.files[rootfs.Name("/photos/one.png")].Data = photo(t, 2)
	photos.add("gone.png", photo(t, 3))
	delete(photos.files, rootfs.Name("/photos/gone.png"))
	tally, err := photos.scan(context.Background(), photos.files, 1)
	if err != nil || tally != (Tally{Changed: 2}) || photos.finder.Searched != 0 {
		t.Fatalf("tally %+v, err %v", tally, err)
	}
	if _, saved := photos.store.Saved[replaced]; saved {
		t.Error("the faces of another photo were kept for the one ingested")
	}
}

func TestScanSettlesAnUnreadablePhotoOnce(t *testing.T) {
	photos := newAlbum()
	broken := photos.add("broken.png", []byte("not a picture"))
	tally, err := photos.scan(context.Background(), photos.files, 5)
	if err != nil || tally != (Tally{Unreadable: 1}) {
		t.Fatalf("tally %+v, err %v", tally, err)
	}
	if faces, saved := photos.store.Saved[broken]; !saved || len(faces) != 0 {
		t.Errorf("saved %v, %v: it must not be tried on every run", faces, saved)
	}
}

func TestScanStopsOnAModelFailureNamingThePhoto(t *testing.T) {
	photos := newAlbum()
	photos.add("one.png", photo(t, 1))
	photos.finder.FailWith = errors.New("another network")
	if _, err := photos.scan(context.Background(), photos.files, 5); err == nil || !strings.Contains(err.Error(), "/photos/one.png") {
		t.Fatalf("err = %v", err)
	}
	if len(photos.store.Saved) != 0 {
		t.Error("a photo the model failed on was marked searched")
	}
}

func TestScanStopsWhenCanceled(t *testing.T) {
	photos := newAlbum()
	photos.add("one.png", photo(t, 1))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := photos.scan(ctx, photos.files, 5); !errors.Is(err, context.Canceled) || photos.finder.Searched != 0 {
		t.Fatalf("err = %v, searched %d", err, photos.finder.Searched)
	}
}
