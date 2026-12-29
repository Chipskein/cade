package videoplan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/rootfs"
)

// Again returns stored with track read again and the other kept, or false when
// its file is gone, changed or above a limit: what was read then stays. files is
// the filesystem at "/" (see rootfs).
//
//	updated, ok, err := planner.Again(ctx, os.DirFS("/"), stored, planner.Frames(describer))
func (p *Planner) Again(ctx context.Context, files fs.FS, stored event.Event, track Track) (event.Event, bool, error) {
	video, unchanged, err := unchangedFile(ctx, files, stored)
	if err != nil || !unchanged {
		return event.Event{}, false, err
	}
	reading, err := p.knownByContent(ctx, stored.Video().SHA256)
	if err != nil {
		return event.Event{}, false, err
	}
	if err := p.readTrack(ctx, video, track, &reading); err != nil {
		return event.Event{}, false, fmt.Errorf("read video %q again: %w", video.absolutePath, err)
	}
	if reading.Video.Status != event.VideoRead {
		return event.Event{}, false, nil
	}
	reading.Text, reading.Video.PartStarts = event.VideoText(reading.Video.Frames, reading.Speech)
	return withReading(stored, reading), true, nil
}

func unchangedFile(ctx context.Context, files fs.FS, stored event.Event) (candidate, bool, error) {
	path := stored.File().Path
	name := rootfs.Name(path)
	info, err := fs.Stat(files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return candidate{}, false, nil
	}
	if err != nil {
		return candidate{}, false, fmt.Errorf("stat video %q: %w", path, err)
	}
	hash, err := hashOf(ctx, files, name)
	if err != nil {
		return candidate{}, false, fmt.Errorf("read video %q: %w", path, err)
	}
	return candidate{files: files, path: name, absolutePath: path, size: info.Size()}, hash == stored.Video().SHA256, nil
}

// withReading replaces the metadata and the text of a stored video.
func withReading(stored event.Event, reading ingest.VideoReading) event.Event {
	metadata := maps.Clone(stored.Metadata)
	if reading.Speech.Status != event.AudioNone {
		maps.Copy(metadata, reading.Speech.Metadata())
	}
	maps.Copy(metadata, reading.Video.Metadata())
	stored.Metadata = metadata
	stored.Content = filesource.EventContent(stored.File().Path, reading.Text)
	return stored
}
