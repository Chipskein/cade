package entity

import (
	"maps"
	"slices"
	"testing"

	"github.com/chipskein/cade/internal/event"
)

func TestAnAudioFileRefersToItsAudio(t *testing.T) {
	metadata := event.File{Path: "/voz/reuniao.m4a"}.Metadata()
	maps.Copy(metadata, event.Audio{SHA256: "a1", Status: event.AudioPending}.Metadata())
	refs := RefsOf(event.Event{Source: event.SourceFile, Metadata: metadata})
	want := Ref{Type: TypeAudio, Key: "a1", Name: "reuniao.m4a", Role: RolePlays}
	if len(refs) != 2 || !slices.Contains(refs, want) {
		t.Fatalf("expected the file and %+v, got %+v", want, refs)
	}
}
