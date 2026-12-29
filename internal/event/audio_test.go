package event

import (
	"reflect"
	"testing"
	"time"
)

var meeting = Audio{SHA256: "a1", Status: AudioTranscribed, Duration: 65 * time.Second, PartStarts: []time.Duration{0, 28400 * time.Millisecond},
	Model: "asr.gguf", Revision: 1, Transcript: "Bom dia.\fO deploy é sexta."}

func TestAudioSurvivesItsMetadata(t *testing.T) {
	if got := (Event{Metadata: meeting.Metadata()}).Audio(); !reflect.DeepEqual(got, meeting) {
		t.Fatalf("expected %+v, got %+v", meeting, got)
	}
	if got := (Event{Metadata: File{Path: "/a.txt"}.Metadata()}).Audio(); got.Status != AudioNone || got.PartStarts != nil {
		t.Fatalf("expected no audio in a text file, got %+v", got)
	}
}

func TestWithoutTranscriptKeepsTheInstants(t *testing.T) {
	ev := Event{Metadata: meeting.Metadata()}
	stored := ev.WithoutTranscript().Audio()
	if stored.Transcript != "" || stored.Model != "" || stored.Revision != 0 || len(stored.PartStarts) != 2 || stored.SHA256 != "a1" {
		t.Fatalf("expected the hash and instants only, got %+v", stored)
	}
	if ev.Audio().Transcript == "" {
		t.Fatal("the original event lost its transcript")
	}
}

func TestSearchableTextOfAnAudio(t *testing.T) {
	silent := meeting
	silent.Transcript = "\f"
	pending := meeting
	pending.Status = AudioPending
	for want, audio := range map[string]Audio{"Áudio: Bom dia.\fO deploy é sexta.": meeting} {
		if got := audio.SearchableText(); got != want {
			t.Errorf("expected %q, got %q", want, got)
		}
	}
	for _, audio := range []Audio{silent, pending, {}} {
		if got := audio.SearchableText(); got != "" {
			t.Errorf("expected no text for %+v, got %q", audio, got)
		}
	}
}
