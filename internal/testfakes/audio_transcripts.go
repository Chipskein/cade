package testfakes

import (
	"context"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.AudioTranscriptIndex = (*FakeEventStore)(nil)

// TranscribedAudio returns the audio of the first transcribed event with this
// hash.
func (f *FakeEventStore) TranscribedAudio(_ context.Context, sha256 string) (event.Audio, bool, error) {
	for _, ev := range f.Events {
		if audio := ev.Audio(); audio.SHA256 == sha256 && audio.Status == event.AudioTranscribed {
			return audio, true, f.FailWith
		}
	}
	return event.Audio{}, false, f.FailWith
}

// OutdatedAudios lists the transcribed, present audio events whose model or
// revision differs.
func (f *FakeEventStore) OutdatedAudios(_ context.Context, model string, revision int) ([]event.Event, error) {
	var outdated []event.Event
	for _, ev := range f.Events {
		audio := ev.Audio()
		if audio.Status == event.AudioTranscribed && ev.File().RemovedAt.IsZero() && (audio.Model != model || audio.Revision != revision) {
			outdated = append(outdated, ev)
		}
	}
	return outdated, f.FailWith
}
