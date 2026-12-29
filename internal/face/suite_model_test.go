package face

import (
	"encoding/json"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/chipskein/cade/internal/imagefile"
)

// The variables `go tool mage evalFaces` sets to the model paths.
const (
	detectorEnv   = "CADE_TEST_FACE_DETECTOR"
	recognizerEnv = "CADE_TEST_FACE_RECOGNIZER"
)

const (
	facesDir      = "../../testdata/faces"
	imagesDir     = "../../testdata/images"
	maxSuitePixel = 50_000_000
)

// How far cade may be from OpenCV running the same models: a box by the
// share it overlaps, a vector by its similarity. The pictures are scaled by
// different filters, so neither is exact.
const (
	minBoxOverlap       = 0.85
	minVectorSimilarity = 0.97
)

// suite is testdata/faces/cases.json: sheets of photos of one person, cut in
// tiles, with what OpenCV finds in them.
type suite struct {
	Crew   crewPhoto
	Sheets []sheet
}

type crewPhoto struct {
	File  string
	Faces int
}

type sheet struct {
	File   string
	Person string
	Tiles  []tile
}

type tile struct {
	NasaID              string `json:"nasa_id"`
	X, Y, Width, Height int
	Box                 []float64
	Vector              []float32
}

func (t tile) cut(from *image.RGBA) *image.RGBA {
	photo := image.NewRGBA(image.Rect(0, 0, t.Width, t.Height))
	draw.Draw(photo, photo.Rect, from, image.Pt(t.X, t.Y), draw.Src)
	return photo
}

// suitePerson is one photo's face.
type suitePerson struct {
	name, photo string
	vector      []float32
}

func loadFinder(t testing.TB) Finder {
	t.Helper()
	paths := []string{os.Getenv(detectorEnv), os.Getenv(recognizerEnv)}
	if paths[0] == "" || paths[1] == "" {
		t.Skip("set " + detectorEnv + " and " + recognizerEnv + ", or run `go tool mage evalFaces`")
	}
	detector, err := NewYuNet(readFile(t, paths[0]))
	if err != nil {
		t.Fatal(err)
	}
	recognizer, err := NewSFace(readFile(t, paths[1]))
	if err != nil {
		t.Fatal(err)
	}
	return NewFinder(detector, recognizer)
}

func readFile(t testing.TB, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func readPicture(t testing.TB, path string) *image.RGBA {
	t.Helper()
	picture, err := imagefile.DecodeUpright(readFile(t, path), maxSuitePixel)
	if err != nil {
		t.Fatal(err)
	}
	return picture
}

func loadSuite(t testing.TB) suite {
	t.Helper()
	var loaded suite
	if err := json.Unmarshal(readFile(t, filepath.Join(facesDir, "cases.json")), &loaded); err != nil {
		t.Fatal(err)
	}
	return loaded
}

func find(t testing.TB, finder Finder, picture *image.RGBA) []Face {
	t.Helper()
	faces, err := finder.Find(picture)
	if err != nil {
		t.Fatal(err)
	}
	return faces
}

func TestFaceSuiteWithModels(t *testing.T) {
	finder, cases := loadFinder(t), loadSuite(t)
	var people []suitePerson
	for _, sheet := range cases.Sheets {
		whole := readPicture(t, filepath.Join(facesDir, sheet.File))
		for _, photo := range sheet.Tiles {
			faces := find(t, finder, photo.cut(whole))
			if len(faces) != 1 {
				t.Errorf("%s, %s: %d faces, want 1", sheet.Person, photo.NasaID, len(faces))
				continue
			}
			checkAgainstOpenCV(t, photo, faces[0])
			people = append(people, suitePerson{sheet.Person, photo.NasaID, faces[0].Vector})
		}
	}
	checkCrew(t, finder, cases.Crew)
	checkFaceless(t, finder)
	reportSeparation(t, people)
}

func checkAgainstOpenCV(t *testing.T, photo tile, got Face) {
	t.Helper()
	if len(photo.Box) == boxValues {
		width, height := float64(photo.Width), float64(photo.Height)
		want := Box{photo.Box[0], photo.Box[1], photo.Box[2], photo.Box[3]}
		box := Box{got.Box.X * width, got.Box.Y * height, got.Box.Width * width, got.Box.Height * height}
		if overlap := box.overlap(want); overlap < minBoxOverlap {
			t.Errorf("%s: box %+v overlaps OpenCV's %+v by %.2f", photo.NasaID, box, want, overlap)
		}
	}
	if len(photo.Vector) == VectorSize {
		similarity := Similarity(photo.Vector, got.Vector)
		t.Logf("%s: similarity to OpenCV's vector %.4f", photo.NasaID, similarity)
		if similarity < minVectorSimilarity {
			t.Errorf("%s: vector too far from OpenCV's", photo.NasaID)
		}
	}
}

func checkCrew(t *testing.T, finder Finder, crew crewPhoto) {
	t.Helper()
	if faces := find(t, finder, readPicture(t, filepath.Join(facesDir, crew.File))); len(faces) != crew.Faces {
		t.Errorf("%s: %d faces, want %d", crew.File, len(faces), crew.Faces)
	}
}

// checkFaceless looks for faces where there are none: screenshots, a
// diagram, a slide and the Earth.
func checkFaceless(t *testing.T, finder Finder) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(imagesDir, "*.[pj][np]g"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("images in %s: %q, %v", imagesDir, paths, err)
	}
	for _, path := range paths {
		if faces := find(t, finder, readPicture(t, path)); len(faces) != 0 {
			t.Errorf("%s: %d faces (%.2f), want none", path, len(faces), faces[0].Confidence)
		}
	}
}

// reportSeparation checks that every pair of photos of one person is above
// the threshold, and logs the pairs of different people above it: those are
// what a review has to reject.
func reportSeparation(t *testing.T, people []suitePerson) {
	t.Helper()
	lowestSame, highestOther, pairs, wrong := math.Inf(1), math.Inf(-1), 0, 0
	for i, a := range people {
		for _, b := range people[i+1:] {
			similarity := Similarity(a.vector, b.vector)
			if a.name == b.name {
				lowestSame = min(lowestSame, similarity)
				continue
			}
			pairs++
			highestOther = max(highestOther, similarity)
			if similarity >= SamePersonSimilarity {
				wrong++
				t.Logf("different people at %.3f: %s and %s", similarity, a.photo, b.photo)
			}
		}
	}
	t.Logf("%d faces; same person at least %.3f; different people at most %.3f, %d of %d pairs above %.3f",
		len(people), lowestSame, highestOther, wrong, pairs, SamePersonSimilarity)
	if lowestSame < SamePersonSimilarity || highestOther >= lowestSame {
		t.Error("the photos of one person are not closer than those of different people")
	}
}

// BenchmarkFindFaces is one photo of 1280 × 1066 with six faces, decoding
// included, and the same without any.
func BenchmarkFindFaces(b *testing.B) {
	finder := loadFinder(b)
	for name, path := range map[string]string{"six faces": filepath.Join(facesDir, "crew.jpg"), "no face": filepath.Join(imagesDir, "photo-earth.jpg")} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				find(b, finder, readPicture(b, path))
			}
		})
	}
}
