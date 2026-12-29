// Package faceindex searches the stored image files for faces and keeps what
// it finds (#23). It runs after the files are ingested, over the images no one
// searched yet, so photos ingested before the feature are covered too.
package faceindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"io"
	"io/fs"
	"log/slog"

	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/imagefile"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/storage"
)

// maxPixels is the limit of the descriptions too: 64 MP is above every phone
// camera, and decoding one stays around 256 MB.
const maxPixels = 64_000_000

// Finder finds the faces of a picture; face.Finder is the real one.
type Finder interface {
	Find(picture *image.RGBA) ([]face.Face, error)
}

// Store is what the scanner needs of a storage.FaceIndex.
type Store interface {
	ImagesWithoutFaceScan(ctx context.Context) ([]storage.ImageFile, error)
	SaveFaces(ctx context.Context, sha256, model string, faces []face.Face) error
}

// Settings bound a run. Model names what finds the faces, kept with them.
type Settings struct {
	Model     string
	MaxBytes  int64
	MaxPerRun int
}

// Tally counts what a run did with the images it had to search.
type Tally struct {
	Searched   int
	Faces      int
	Unreadable int
	// Changed images are no longer what was ingested, or are gone: the next
	// ingestion of their folder settles them.
	Changed int
	Pending int
}

// Done is how many images were dealt with, for the progress.
func (t Tally) Done() int { return t.Searched + t.Unreadable + t.Changed }

// Scanner searches images one at a time.
type Scanner struct {
	store    Store
	files    fs.FS
	load     func() (Finder, error)
	settings Settings
	logger   *slog.Logger
	finder   Finder
	tally    Tally
}

// NewScanner reads the images from files, rooted at "/" (see rootfs), and
// calls load once, only if there is an image to search.
//
//	tally, err := faceindex.NewScanner(store, files, load, settings, logger).Scan(ctx, progress)
func NewScanner(store Store, files fs.FS, load func() (Finder, error), settings Settings, logger *slog.Logger) *Scanner {
	return &Scanner{store: store, files: files, load: load, settings: settings, logger: logger}
}

// Scan searches up to MaxPerRun images, keeping the faces of each as it goes,
// so an interrupted run loses at most one. progress follows each image.
func (s *Scanner) Scan(ctx context.Context, progress func(tally Tally, total int)) (Tally, error) {
	images, err := s.store.ImagesWithoutFaceScan(ctx)
	if err != nil {
		return s.tally, err
	}
	total := len(images)
	for _, file := range images {
		if s.tally.Searched+s.tally.Unreadable >= s.settings.MaxPerRun {
			break
		}
		if err := ctx.Err(); err != nil {
			return s.tally, err
		}
		if err := s.search(ctx, file); err != nil {
			return s.tally, fmt.Errorf("search %q for faces: %w", file.Path, err)
		}
		progress(s.tally, total)
	}
	s.tally.Pending = total - s.tally.Done()
	return s.tally, nil
}

func (s *Scanner) search(ctx context.Context, file storage.ImageFile) error {
	raw, err := s.read(file)
	if err != nil {
		s.logger.Debug("image not searched for faces", "path", file.Path, "error", err.Error())
		s.tally.Changed++
		return nil
	}
	picture, err := imagefile.DecodeUpright(raw, maxPixels)
	if err != nil {
		s.logger.Debug("image unreadable, searched as having no faces", "path", file.Path, "error", err.Error())
		s.tally.Unreadable++
		return s.store.SaveFaces(ctx, file.SHA256, s.settings.Model, nil)
	}
	faces, err := s.find(picture)
	if err != nil {
		return err
	}
	s.tally.Searched++
	s.tally.Faces += len(faces)
	return s.store.SaveFaces(ctx, file.SHA256, s.settings.Model, faces)
}

// read returns the file's bytes if they still are the image that was ingested:
// another photo saved over it must not give its faces to the old one.
func (s *Scanner) read(file storage.ImageFile) ([]byte, error) {
	opened, err := s.files.Open(rootfs.Name(file.Path))
	if err != nil {
		return nil, err
	}
	defer opened.Close()
	raw, err := io.ReadAll(io.LimitReader(opened, s.settings.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != file.SHA256 {
		return nil, fmt.Errorf("the first %d bytes have SHA-256 %s, expected %s as ingested", len(raw), got, file.SHA256)
	}
	return raw, nil
}

func (s *Scanner) find(picture *image.RGBA) ([]face.Face, error) {
	if s.finder == nil {
		finder, err := s.load()
		if err != nil {
			return nil, err
		}
		s.finder = finder
	}
	return s.finder.Find(picture)
}
