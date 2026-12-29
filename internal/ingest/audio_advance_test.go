package ingest

import (
	"maps"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
)

func audioVersion(modified time.Time, status event.AudioStatus) event.Event {
	metadata := event.File{Path: "/audios/a.mp3", ModifiedAt: modified}.Metadata()
	if status != event.AudioNone {
		maps.Copy(metadata, event.Audio{SHA256: "a1", Status: status}.Metadata())
	}
	return event.Event{Source: event.SourceFile, Metadata: metadata}
}

func TestAnUnchangedAudioIsReplacedOnlyWhenDealtWith(t *testing.T) {
	cases := map[string]struct {
		stored, incoming event.AudioStatus
		want             bool
	}{
		"name only, now waiting":     {event.AudioNone, event.AudioPending, true},
		"name only, now transcribed": {event.AudioNone, event.AudioTranscribed, true},
		"name only, still":           {event.AudioNone, event.AudioNone, false},
		"waiting, now transcribed":   {event.AudioPending, event.AudioTranscribed, true},
		"waiting, now unreadable":    {event.AudioPending, event.AudioUnreadable, true},
		"waiting, still":             {event.AudioPending, event.AudioPending, false},
		"waiting, audio turned off":  {event.AudioPending, event.AudioNone, false},
		"transcribed, turned off":    {event.AudioTranscribed, event.AudioNone, false},
		"unreadable, transcribed":    {event.AudioUnreadable, event.AudioTranscribed, false},
	}
	modified := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	for name, test := range cases {
		if got := replaces(audioVersion(modified, test.incoming), audioVersion(modified, test.stored)); got != test.want {
			t.Errorf("%s: replaces = %v, want %v", name, got, test.want)
		}
	}
	if !replaces(audioVersion(modified.Add(time.Hour), event.AudioNone), audioVersion(modified, event.AudioTranscribed)) {
		t.Error("a newer file replaces what was stored, transcribed or not")
	}
}
