// Package audioplan transcribes the audios of a run before the file collector
// runs and the embedder loads (#59): the collector has neither the speech
// model nor the store, and the two models must never add up in memory.
package audioplan

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/transcription"
)

// Store is what planning reads from the database.
type Store interface {
	IsForgotten(ctx context.Context, uid string) (bool, error)
	StoredEvent(ctx context.Context, uid string) (event.Event, bool, error)
	storage.AudioTranscriptIndex
}

// Settings are the limits of one run.
type Settings struct {
	MaxBytes  int64
	MaxPerRun int
}

// Tally counts what planning did with the audios of a run.
type Tally struct {
	Transcribed int
	Reused      int
	Pending     int
	Unreadable  int
}

// Done is how many audios were dealt with.
func (t Tally) Done() int {
	return t.Transcribed + t.Reused + t.Pending + t.Unreadable
}

// Planner decides, file by file, what the collector stores for each audio.
type Planner struct {
	store    Store
	listener *transcription.Listener
	settings Settings
	logger   *slog.Logger
	readings ingest.AudioReadings
	tally    Tally
	attempts int
}

// NewPlanner plans against store. The caller closes the listener.
//
//	planner := audioplan.NewPlanner(store, listener, settings, logger)
func NewPlanner(store Store, listener *transcription.Listener, settings Settings, logger *slog.Logger) *Planner {
	return &Planner{store: store, listener: listener, settings: settings, logger: logger, readings: ingest.AudioReadings{}}
}

// Readings are the audios planned so far, for the file collector.
func (p *Planner) Readings() ingest.AudioReadings { return p.readings }

// Tally is what the run did so far.
func (p *Planner) Tally() Tally { return p.tally }

// PlanDirectory plans the audios under root (files is root opened), seen
// through the same filters as the file collector.
func (p *Planner) PlanDirectory(ctx context.Context, files fs.FS, root string, opts filesource.Options) error {
	return p.visitUnsettled(ctx, files, root, opts, func(audio candidate) error {
		reading, err := p.read(ctx, files, audio)
		if err != nil {
			return fmt.Errorf("transcribe audio %q: %w", audio.absolutePath, err)
		}
		p.readings[audio.absolutePath] = reading
		return nil
	})
}

// CountUnsettled is how many audios under root PlanDirectory will look at,
// without reading any.
func (p *Planner) CountUnsettled(ctx context.Context, files fs.FS, root string, opts filesource.Options) (int, error) {
	count := 0
	err := p.visitUnsettled(ctx, files, root, opts, func(candidate) error {
		count++
		return nil
	})
	return count, err
}

// candidate is an audio file whose transcript is not stored.
type candidate struct {
	absolutePath string
	path         string
	size         int64
}

func (p *Planner) visitUnsettled(ctx context.Context, files fs.FS, root string, opts filesource.Options, visit func(candidate) error) error {
	return filesource.Walk(ctx, files, root, opts, func(path string, entry fs.DirEntry) error {
		if !audiofile.IsAudio(path) {
			return nil
		}
		absolutePath := event.FilePathUnder(root, path)
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("stat %q: %w", absolutePath, err)
		}
		settled, err := p.alreadySettled(ctx, absolutePath, info)
		if err != nil || settled {
			return err
		}
		return visit(candidate{absolutePath: absolutePath, path: path, size: info.Size()})
	})
}

// alreadySettled skips, without reading the file, an audio stored at this
// version and already transcribed or found unreadable, and a forgotten one.
func (p *Planner) alreadySettled(ctx context.Context, absolutePath string, info fs.FileInfo) (bool, error) {
	uid := event.StableID(event.SourceFile, absolutePath)
	if forgotten, err := p.store.IsForgotten(ctx, uid); err != nil || forgotten {
		return forgotten, err
	}
	stored, known, err := p.store.StoredEvent(ctx, uid)
	if err != nil || !known {
		return false, err
	}
	revision, _ := stored.Revision()
	status := stored.Audio().Status
	return revision == info.ModTime().UnixNano() && (status == event.AudioTranscribed || status == event.AudioUnreadable), nil
}

// read returns an error only for a cancelled run or a failure of the model or
// the store: what is wrong with a file costs that file.
func (p *Planner) read(ctx context.Context, files fs.FS, audio candidate) (event.Audio, error) {
	if audio.size > p.settings.MaxBytes {
		return p.unreadable(audio.absolutePath, fmt.Errorf("%d bytes, limit %d", audio.size, p.settings.MaxBytes)), nil
	}
	raw, err := fs.ReadFile(files, audio.path)
	if err != nil {
		return p.unreadable(audio.absolutePath, err), nil
	}
	reused, found, err := p.store.TranscribedAudio(ctx, transcription.Hash(raw))
	if err != nil {
		return event.Audio{}, err
	}
	if found {
		p.tally.Reused++
		return reused, nil
	}
	return p.listen(ctx, audio.absolutePath, raw)
}

// listen transcribes raw while the run's limit allows; past it the audio
// waits.
func (p *Planner) listen(ctx context.Context, name string, raw []byte) (event.Audio, error) {
	audio, err := p.listener.Inspect(ctx, name, raw)
	if err != nil {
		return event.Audio{}, err
	}
	if audio.Status == event.AudioPending && p.attempts < p.settings.MaxPerRun {
		p.attempts++
		if audio, err = p.listener.Listen(ctx, name, raw, audio); err != nil {
			return event.Audio{}, err
		}
	}
	p.count(audio.Status)
	return audio, nil
}

func (p *Planner) count(status event.AudioStatus) {
	switch status {
	case event.AudioTranscribed:
		p.tally.Transcribed++
	case event.AudioPending:
		p.tally.Pending++
	case event.AudioUnreadable:
		p.tally.Unreadable++
	}
}

func (p *Planner) unreadable(name string, reason error) event.Audio {
	p.logger.Debug("audio not read", "path", name, "reason", reason.Error())
	p.count(event.AudioUnreadable)
	return event.Audio{Status: event.AudioUnreadable}
}
