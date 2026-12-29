package audioplan

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/transcription"
)

func transcribedEvent(path, raw string) event.Event {
	metadata := event.File{Path: path, ModifiedAt: planTime}.Metadata()
	old := event.Audio{SHA256: transcription.Hash([]byte(raw)), Status: event.AudioTranscribed, Model: "antigo.gguf"}
	for key, value := range old.Metadata() {
		metadata[key] = value
	}
	return event.Event{Source: event.SourceFile, Content: "a.wav\nÁudio: antigo", Metadata: metadata}
}

func TestTranscribeAgainReplacesTheTranscript(t *testing.T) {
	world := newPlanWorld()
	files := fstest.MapFS{rootfs.Name("/audios/a.wav"): audioFile(spokenFile)}
	stored := transcribedEvent("/audios/a.wav", spokenFile)
	updated, ok, err := TranscribeAgain(context.Background(), files, world.planner.listener, stored)
	if err != nil || !ok || updated.Content != "a.wav\nÁudio: o deploy ficou para sexta" || updated.Audio().Model != "asr.gguf" {
		t.Fatalf("updated = %+v (%v, %v)", updated, ok, err)
	}
	if stored.Audio().Model != "antigo.gguf" {
		t.Error("the stored event was changed in place")
	}
}

func TestTranscribeAgainSkipsAGoneOrChangedFile(t *testing.T) {
	stored := transcribedEvent("/audios/a.wav", spokenFile)
	for name, files := range map[string]fstest.MapFS{"gone": {}, "changed": {rootfs.Name("/audios/a.wav"): audioFile("outra")}} {
		world := newPlanWorld()
		if _, ok, err := TranscribeAgain(context.Background(), files, world.planner.listener, stored); ok || err != nil || world.loads != 0 {
			t.Errorf("%s: ok = %v, err = %v, %d loads", name, ok, err, world.loads)
		}
	}
}

func TestTranscribeAgainStopsAtAModelFailure(t *testing.T) {
	world := newPlanWorld()
	world.model.FailWith = errors.New("out of memory")
	files := fstest.MapFS{rootfs.Name("/audios/a.wav"): audioFile(spokenFile)}
	if _, _, err := TranscribeAgain(context.Background(), files, world.planner.listener, transcribedEvent("/audios/a.wav", spokenFile)); !errors.Is(err, world.model.FailWith) {
		t.Errorf("error = %v", err)
	}
}
