package testfakes

import (
	"context"
	"testing"

	"github.com/chipskein/cade/internal/event"
)

func TestFakeStoreFindsTranscribedAudios(t *testing.T) {
	audio := event.Audio{SHA256: "a1", Status: event.AudioTranscribed, Model: "asr", Revision: 1}
	store := &FakeEventStore{Events: []event.Event{{Metadata: event.Audio{SHA256: "a2", Status: event.AudioPending}.Metadata()}, {Metadata: audio.Metadata()}}}
	if found, known, err := store.TranscribedAudio(context.Background(), "a1"); err != nil || !known || found.Model != "asr" {
		t.Fatalf("expected the transcribed audio, got %+v (%v, %v)", found, known, err)
	}
	if _, known, _ := store.TranscribedAudio(context.Background(), "a2"); known {
		t.Fatal("a waiting audio is not transcribed")
	}
	for revision, want := range map[int]int{1: 0, 2: 1} {
		if outdated, err := store.OutdatedAudios(context.Background(), "asr", revision); err != nil || len(outdated) != want {
			t.Errorf("revision %d: expected %d outdated, got %d (%v)", revision, want, len(outdated), err)
		}
	}
}
