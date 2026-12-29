package transcription

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/llm"
)

// Revision changes when the same model would write another transcript: how
// audio is cut, or the reply read. `cade reindex --transcripts` then redoes
// the stored ones.
const Revision = 1

// ClosableTranscriber is the speech model; it holds memory until closed.
type ClosableTranscriber interface {
	llm.Transcriber
	Close() error
}

// Loader loads the speech model. It is called for the first audio that needs
// it, so a run with nothing new never loads it.
type Loader func() (ClosableTranscriber, error)

// Recording is a sound to transcribe: an audio file, or the sound of a video.
type Recording struct {
	// Name only appears in the debug log.
	Name   string
	SHA256 string
	// Open plays it from the start; it is called more than once.
	Open        func() (audiofile.Stream, error)
	MaxDuration time.Duration
}

// Listener turns a recording into its transcript: shared by `ingest` and
// `reindex --transcripts`.
type Listener struct {
	reader      audiofile.Reader
	load        Loader
	model       string
	maxDuration time.Duration
	logger      *slog.Logger
	loaded      ClosableTranscriber
	onLoad      func()
	onProgress  func(done, total time.Duration)
}

// NewListener transcribes audios of up to maxDuration as model, the file name
// kept with each transcript.
//
//	listener := transcription.NewListener(audiofile.DecoderReader{}, load, "Qwen3-ASR-1.7B-Q8_0.gguf", 2*time.Hour, logger)
//	defer listener.Close()
func NewListener(reader audiofile.Reader, load Loader, model string, maxDuration time.Duration, logger *slog.Logger) *Listener {
	return &Listener{reader: reader, load: load, model: model, maxDuration: maxDuration, logger: logger,
		onLoad: func() {}, onProgress: func(time.Duration, time.Duration) {}}
}

// WithModelLoading reports when the model starts loading, once.
func (l *Listener) WithModelLoading(onLoad func()) *Listener {
	l.onLoad = onLoad
	return l
}

// WithProgress reports how much of the current audio is done.
func (l *Listener) WithProgress(onProgress func(done, total time.Duration)) *Listener {
	l.onProgress = onProgress
	return l
}

// Hash identifies an audio by its bytes.
func Hash(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func (l *Listener) fileRecording(name string, raw []byte) Recording {
	return Recording{Name: name, SHA256: Hash(raw), MaxDuration: l.maxDuration, Open: func() (audiofile.Stream, error) { return l.reader.Open(raw) }}
}

// Inspect is InspectRecording for the bytes of an audio file.
func (l *Listener) Inspect(ctx context.Context, name string, raw []byte) (event.Audio, error) {
	return l.InspectRecording(ctx, l.fileRecording(name, raw))
}

// InspectRecording plays recording to its end, without the model: it waits to
// be transcribed, or is unreadable when it does not decode or is too long. An
// error is a cancelled run.
func (l *Listener) InspectRecording(ctx context.Context, recording Recording) (event.Audio, error) {
	audio := event.Audio{SHA256: recording.SHA256, Status: event.AudioPending}
	length, err := lengthOfRecording(ctx, recording)
	if ctx.Err() != nil {
		return event.Audio{}, ctx.Err()
	}
	if err != nil {
		return l.unreadable(recording, err), nil
	}
	audio.Duration = length
	return audio, nil
}

func lengthOfRecording(ctx context.Context, recording Recording) (time.Duration, error) {
	stream, err := recording.Open()
	if err != nil {
		return 0, err
	}
	defer stream.Close()
	return Length(ctx, stream, recording.MaxDuration)
}

// Listen is ListenRecording for the bytes of an audio file.
func (l *Listener) Listen(ctx context.Context, name string, raw []byte, audio event.Audio) (event.Audio, error) {
	recording := l.fileRecording(name, raw)
	recording.SHA256 = audio.SHA256
	return l.ListenRecording(ctx, recording, audio)
}

// ListenRecording transcribes recording, which InspectRecording said is
// waiting, as audio. An error is a failure of the model or a cancelled run.
func (l *Listener) ListenRecording(ctx context.Context, recording Recording, audio event.Audio) (event.Audio, error) {
	if err := l.ensureLoaded(); err != nil {
		return event.Audio{}, err
	}
	stream, err := recording.Open()
	if err != nil {
		return l.unreadable(recording, err), nil
	}
	defer stream.Close()
	parts, err := Transcribe(ctx, stream, l.loaded, func(done time.Duration) { l.onProgress(done, audio.Duration) })
	var modelError ModelError
	if ctx.Err() != nil || errors.As(err, &modelError) {
		return event.Audio{}, errors.Join(ctx.Err(), err)
	}
	if err != nil {
		return l.unreadable(recording, err), nil
	}
	return l.transcribed(audio, parts), nil
}

func (l *Listener) transcribed(audio event.Audio, parts []Part) event.Audio {
	texts := make([]string, len(parts))
	audio.PartStarts = make([]time.Duration, len(parts))
	for index, part := range parts {
		texts[index], audio.PartStarts[index] = part.Text, part.Start
	}
	audio.Status, audio.Model, audio.Revision = event.AudioTranscribed, l.model, Revision
	audio.Transcript = strings.Join(texts, event.TranscriptSeparator)
	return audio
}

func (l *Listener) unreadable(recording Recording, reason error) event.Audio {
	l.logger.Debug("audio not read", "path", recording.Name, "reason", reason.Error())
	return event.Audio{SHA256: recording.SHA256, Status: event.AudioUnreadable}
}

func (l *Listener) ensureLoaded() error {
	if l.loaded != nil {
		return nil
	}
	l.onLoad()
	loaded, err := l.load()
	if err != nil {
		return err
	}
	l.loaded = loaded
	return nil
}

// Close frees the model if it was loaded; the next audio loads it again.
func (l *Listener) Close() error {
	if l.loaded == nil {
		return nil
	}
	err := l.loaded.Close()
	l.loaded = nil
	return err
}
