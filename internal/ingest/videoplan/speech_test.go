package videoplan

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/syntheticaudio"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/transcription"
)

func speakingWorld(model *testfakes.FakeTranscriber) (*planWorld, *transcription.Listener) {
	world := newPlanWorld()
	world.reader.Videos[meeting].Sound = func() audiofile.Stream {
		return &testfakes.FakeAudioStream{Samples: syntheticaudio.Speech(llm.AudioSampleRate, llm.AudioSampleRate)}
	}
	load := func() (transcription.ClosableTranscriber, error) { return model, nil }
	return world, transcription.NewListener(audiofile.DecoderReader{}, load, "asr.gguf", time.Minute, discardLogger())
}

func (w *planWorld) planSpeech(t *testing.T, files fstest.MapFS, listener *transcription.Listener) {
	t.Helper()
	if err := w.planner.Plan(context.Background(), directoryOf(files), w.planner.Speech(listener)); err != nil {
		t.Fatalf("plan: %v", err)
	}
}

func TestSpeechJoinsThePicturesInTheOrderOfTheVideo(t *testing.T) {
	world, listener := speakingWorld(&testfakes.FakeTranscriber{Replies: []string{"o deploy ficou para sexta"}})
	files := fstest.MapFS{"a.mp4": videoOf(meeting), "b.mp4": videoOf(otherMeeting)}
	world.planFrames(t, files)
	world.planSpeech(t, files, listener)
	got := world.reading("a.mp4")
	want := "Imagem: Um terminal.\fÁudio: o deploy ficou para sexta\fImagem: Um terminal.\fImagem: Um terminal."
	if got.Text != want || got.Speech.SHA256 != got.Video.SHA256 || len(got.Video.PartStarts) != 4 {
		t.Errorf("reading = %+v", got)
	}
	if other := world.reading("b.mp4"); other.Speech.Status != event.AudioPending || other.Video.FramesStatus != event.CaptionPending {
		t.Errorf("a video past the limit waits whole: %+v", other)
	}
	if tally := world.planner.Tally(); tally != (Tally{Read: 1, Pending: 1}) {
		t.Errorf("a video read by both models counts once: %+v", tally)
	}
}

// Audio turned on after the pictures were described.
func TestSpeechCompletesAStoredVideo(t *testing.T) {
	world, listener := speakingWorld(&testfakes.FakeTranscriber{Replies: []string{"bom dia"}})
	files := fstest.MapFS{"a.mp4": videoOf(meeting)}
	hash, _ := hashOf(context.Background(), files, "a.mp4")
	frame := event.VideoFrame{At: time.Minute, Image: event.Image{SHA256: "f1", Description: "um gráfico"}}
	world.store.Events = append(world.store.Events, storedVideo(planTime, event.Video{SHA256: hash, Status: event.VideoRead,
		FramesStatus: event.CaptionDescribed, Frames: []event.VideoFrame{frame}}))
	world.planSpeech(t, files, listener)
	if got := world.reading("a.mp4"); got.Text != "Áudio: bom dia\fImagem: um gráfico" || world.loads != 0 {
		t.Errorf("reading = %+v after %d loads of the vision model", got, world.loads)
	}
}

func TestAVideoWithoutSoundIsSettled(t *testing.T) {
	model := &testfakes.FakeTranscriber{}
	world, listener := speakingWorld(model)
	world.planSpeech(t, fstest.MapFS{"b.mp4": videoOf(otherMeeting)}, listener)
	got := world.reading("b.mp4")
	if got.Speech.Status != event.AudioUnreadable || got.Video.Status != event.VideoRead || len(model.Samples) != 0 {
		t.Errorf("reading = %+v after %d calls", got, len(model.Samples))
	}
	if !settledIn(got, world.planner.Speech(listener)) {
		t.Error("expected no other try")
	}
}

func TestACopyInTheSameRunIsHeardOnce(t *testing.T) {
	model := &testfakes.FakeTranscriber{Replies: []string{"bom dia"}}
	world, listener := speakingWorld(model)
	world.planner.settings.MaxPerRun = 2
	world.planSpeech(t, fstest.MapFS{"a.mp4": videoOf(meeting), "b.mp4": videoOf(meeting)}, listener)
	if len(model.Samples) != 1 || world.reading("b.mp4").Text != "Áudio: bom dia" {
		t.Errorf("%d calls, copy = %+v", len(model.Samples), world.reading("b.mp4"))
	}
}

func TestAFailureOfTheSpeechModelStopsThePlan(t *testing.T) {
	failure := errors.New("out of memory")
	world, listener := speakingWorld(&testfakes.FakeTranscriber{FailWith: failure})
	err := world.planner.Plan(context.Background(), directoryOf(fstest.MapFS{"a.mp4": videoOf(meeting)}), world.planner.Speech(listener))
	if !errors.Is(err, failure) {
		t.Errorf("error = %v", err)
	}
}
