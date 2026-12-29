package videoplan

import (
	"context"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/transcription"
)

// SpeechTrack transcribes the sound of the videos.
type SpeechTrack struct {
	listener    *transcription.Listener
	maxDuration time.Duration
}

var _ Track = (*SpeechTrack)(nil)

// Speech transcribes with listener, which the caller closes.
func (p *Planner) Speech(listener *transcription.Listener) *SpeechTrack {
	return &SpeechTrack{listener: listener, maxDuration: p.settings.MaxDuration}
}

func (t *SpeechTrack) settled(reading ingest.VideoReading) bool {
	return reading.Speech.Status == event.AudioTranscribed || reading.Speech.Status == event.AudioUnreadable
}

func (t *SpeechTrack) borrow(from ingest.VideoReading, to *ingest.VideoReading) {
	to.Speech, to.Video.Duration = from.Speech, from.Video.Duration
}

func (t *SpeechTrack) wait(to *ingest.VideoReading) {
	to.Speech = event.Audio{SHA256: to.Video.SHA256, Status: event.AudioPending}
}

// read leaves a video without sound, or with one that does not decode, as
// unreadable: it is tried again only when the file changes.
func (t *SpeechTrack) read(ctx context.Context, opened openedVideo, to *ingest.VideoReading) error {
	recording := transcription.Recording{Name: opened.path, SHA256: to.Video.SHA256, Open: opened.Soundtrack, MaxDuration: t.maxDuration}
	speech, err := t.listener.InspectRecording(ctx, recording)
	if err != nil {
		return err
	}
	if speech.Status == event.AudioPending {
		if speech, err = t.listener.ListenRecording(ctx, recording, speech); err != nil {
			return err
		}
	}
	to.Speech, to.Video.Duration = speech, opened.Duration()
	return nil
}
