package audioplan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/transcription"
)

// TranscribeAgain returns stored with the transcript listener writes now, or
// false when its file is gone or its bytes changed: the next `ingest` hears
// that version. files is the filesystem at "/" (see rootfs).
//
//	updated, ok, err := audioplan.TranscribeAgain(ctx, os.DirFS("/"), listener, stored)
func TranscribeAgain(ctx context.Context, files fs.FS, listener *transcription.Listener, stored event.Event) (event.Event, bool, error) {
	path := stored.File().Path
	raw, err := fs.ReadFile(files, rootfs.Name(path))
	if errors.Is(err, fs.ErrNotExist) {
		return event.Event{}, false, nil
	}
	if err != nil {
		return event.Event{}, false, fmt.Errorf("read audio %q: %w", path, err)
	}
	if transcription.Hash(raw) != stored.Audio().SHA256 {
		return event.Event{}, false, nil
	}
	audio, err := listener.Listen(ctx, path, raw, stored.Audio())
	if err != nil {
		return event.Event{}, false, fmt.Errorf("transcribe audio %q: %w", path, err)
	}
	return withAudio(stored, audio), true, nil
}

// withAudio replaces the audio metadata and the text of a stored event.
func withAudio(stored event.Event, audio event.Audio) event.Event {
	metadata := maps.Clone(stored.Metadata)
	maps.Copy(metadata, audio.Metadata())
	stored.Metadata = metadata
	stored.Content = filesource.EventContent(stored.File().Path, audio.SearchableText())
	return stored
}
