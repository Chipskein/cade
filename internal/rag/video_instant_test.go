package rag

import (
	"maps"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/chunking"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

// The sound has starts of its own; the ones of the whole text are cited.
func TestAVideoIsCitedAtTheInstantOfItsPart(t *testing.T) {
	speech := event.Audio{Status: event.AudioTranscribed, Transcript: "bom dia\fo orçamento", PartStarts: []time.Duration{0, 195 * time.Second}}
	frame := event.VideoFrame{At: 40 * time.Second, Image: event.Image{SHA256: "a", Status: event.CaptionDescribed, Description: "um gráfico"}}
	text, starts := event.VideoText([]event.VideoFrame{frame}, speech)
	metadata := event.File{Path: "/videos/reuniao.mp4"}.Metadata()
	maps.Copy(metadata, speech.Metadata())
	maps.Copy(metadata, event.Video{Status: event.VideoRead, PartStarts: starts}.Metadata())
	content := "reuniao.mp4\n" + text
	spans := chunking.Split(content)
	for index, want := range []string{"reuniao.mp4, 0:00", "reuniao.mp4, 0:40", "reuniao.mp4, 3:15"} {
		hit := storage.ScoredEvent{Event: event.Event{Source: event.SourceFile, Content: content, Metadata: metadata},
			Chunk: storage.Chunk{Ordinal: index, Start: spans[index].Start, End: spans[index].End}, ChunkCount: len(spans)}
		if got := EvidenceNote(hit, time.UTC, PromptWording); got != want {
			t.Errorf("part %d is cited as %q, want %q", index, got, want)
		}
	}
}
