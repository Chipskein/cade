package filesource

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest"
)

func TestCollectGivesAVideoWhatItShowsAndWhatWasSaid(t *testing.T) {
	tree := fstest.MapFS{"reuniao.mp4": {Data: []byte{0xff}, ModTime: modified}, "muda.mp4": {Data: []byte{0xff}, ModTime: modified}, "outra.mp4": {Data: []byte{0xff}, ModTime: modified}}
	spoken := ingest.VideoReading{Text: "Imagem: um gráfico\fÁudio: bom dia",
		Video:  event.Video{SHA256: "v1", Status: event.VideoRead, PartStarts: []time.Duration{0, time.Second}},
		Speech: event.Audio{SHA256: "v1", Status: event.AudioTranscribed, Transcript: "bom dia", PartStarts: []time.Duration{time.Second}}}
	silent := ingest.VideoReading{Video: event.Video{SHA256: "v2", Status: event.VideoRead, FramesStatus: event.CaptionPending}}
	opts := Options{MaxFileBytes: 100, Videos: ingest.VideoReadings{"/root/reuniao.mp4": spoken, "/root/muda.mp4": silent}}
	events := map[string]event.Event{}
	err := NewCollector(tree, "/root", opts).CollectEvents(context.Background(), func(ev event.Event) error {
		events[ev.File().Path] = ev
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	watched := events["/root/reuniao.mp4"]
	if watched.Content != "reuniao.mp4\nImagem: um gráfico\fÁudio: bom dia" || len(watched.Video().PartStarts) != 2 || watched.Audio().Transcript != "bom dia" {
		t.Errorf("video = %q, %+v, %+v", watched.Content, watched.Video(), watched.Audio())
	}
	if waiting := events["/root/muda.mp4"]; waiting.Audio().Status != event.AudioNone || waiting.Video().FramesStatus != event.CaptionPending {
		t.Errorf("video without its sound read = %+v", waiting.Metadata)
	}
	if other := events["/root/outra.mp4"]; other.Content != "outra.mp4" || other.Video().Status != event.VideoNone {
		t.Errorf("other video = %+v", other)
	}
}
