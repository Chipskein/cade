package filesource

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest"
)

func TestCollectGivesAnAudioItsTranscript(t *testing.T) {
	tree := fstest.MapFS{"reuniao.mp3": {Data: []byte{0xff}, ModTime: modified}, "outra.mp3": {Data: []byte{0xff}, ModTime: modified}}
	audio := event.Audio{SHA256: "a1", Status: event.AudioTranscribed, PartStarts: []time.Duration{0, 28 * time.Second}, Transcript: "bom dia\faté sexta"}
	opts := Options{MaxFileBytes: 100, Audios: ingest.AudioReadings{"/root/reuniao.mp3": audio}}
	events := map[string]event.Event{}
	err := NewCollector(tree, "/root", opts).CollectEvents(context.Background(), func(ev event.Event) error {
		events[ev.File().Path] = ev
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	heard := events["/root/reuniao.mp3"]
	if heard.Content != "reuniao.mp3\nÁudio: bom dia\faté sexta" || heard.Audio().Status != event.AudioTranscribed || len(heard.Audio().PartStarts) != 2 {
		t.Errorf("audio = %q, %+v", heard.Content, heard.Audio())
	}
	if other := events["/root/outra.mp3"]; other.Content != "outra.mp3" || other.Audio().Status != event.AudioNone {
		t.Errorf("other audio = %q, %+v", other.Content, other.Audio())
	}
}
