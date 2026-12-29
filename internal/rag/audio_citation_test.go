package rag

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

const threeParts = "reuniao.m4a\nÁudio: bom dia\fo deploy é sexta\faté logo"

func audioHit(phrase string) storage.ScoredEvent {
	metadata := event.File{Path: "/voz/reuniao.m4a"}.Metadata()
	starts := []time.Duration{0, 12*time.Minute + 40*time.Second, time.Hour + 2*time.Minute + 3*time.Second}
	maps.Copy(metadata, event.Audio{Status: event.AudioTranscribed, PartStarts: starts}.Metadata())
	start := strings.Index(threeParts, phrase)
	return storage.ScoredEvent{Event: event.Event{Source: event.SourceFile, Content: threeParts, Metadata: metadata},
		Chunk: storage.Chunk{Start: start, End: start + len(phrase)}, ChunkCount: 3}
}

func TestEvidenceNoteNamesTheFileAndTheInstant(t *testing.T) {
	for phrase, want := range map[string]string{"bom dia": "reuniao.m4a, 0:00", "deploy": "reuniao.m4a, 12:40", "logo": "reuniao.m4a, 1:02:03"} {
		if got := EvidenceNote(audioHit(phrase), time.UTC, PromptWording); got != want {
			t.Errorf("%q: note = %q, want %q", phrase, got, want)
		}
	}
}

func TestCitedInstantNeedsAnAudioAndAChunk(t *testing.T) {
	neighbor := audioHit("deploy")
	neighbor.Chunk = storage.Chunk{}
	if instant, known := CitedInstant(neighbor); known {
		t.Errorf("a time neighbor has no instant, got %v", instant)
	}
	if instant, known := CitedInstant(pdfHit("segunda")); known {
		t.Errorf("a PDF has no instant, got %v", instant)
	}
}
