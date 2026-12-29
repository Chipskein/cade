package transcription

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testfakes"
)

const testLimit = time.Minute

func testListener(model *testfakes.FakeTranscriber, loads *int) *Listener {
	reader := &testfakes.FakeAudioReader{Streams: map[string]func() audiofile.Stream{
		"curto": func() audiofile.Stream { return &testfakes.FakeAudioStream{Samples: speech(40 * time.Second)} },
		"longo": func() audiofile.Stream { return &testfakes.FakeAudioStream{Samples: speech(2 * time.Minute)} },
		"ruim": func() audiofile.Stream {
			return &testfakes.FakeAudioStream{Samples: speech(time.Second), FailWith: errors.New("bad block")}
		},
	}}
	load := func() (ClosableTranscriber, error) { *loads++; return model, nil }
	return NewListener(reader, load, "asr.gguf", testLimit, slog.New(slog.NewJSONHandler(io.Discard, nil)))
}

func TestInspectNeverLoadsTheModel(t *testing.T) {
	loads := 0
	listener := testListener(&testfakes.FakeTranscriber{}, &loads)
	for raw, want := range map[string]event.AudioStatus{"curto": event.AudioPending, "longo": event.AudioUnreadable, "ruim": event.AudioUnreadable, "texto": event.AudioUnreadable} {
		audio, err := listener.Inspect(context.Background(), raw, []byte(raw))
		if err != nil || audio.Status != want || audio.SHA256 != Hash([]byte(raw)) {
			t.Errorf("%s: expected %s, got %+v (err %v)", raw, want, audio, err)
		}
	}
	if loads != 0 {
		t.Errorf("expected no model load, got %d", loads)
	}
}

func TestListenLoadsTheModelOnceAndFreesIt(t *testing.T) {
	loads := 0
	model := &testfakes.FakeTranscriber{Replies: []string{"bom dia", "até sexta"}}
	var reported []time.Duration
	listener := testListener(model, &loads).WithProgress(func(done, total time.Duration) { reported = append(reported, done, total) })
	waiting, _ := listener.Inspect(context.Background(), "a", []byte("curto"))
	audio, err := listener.Listen(context.Background(), "a", []byte("curto"), waiting)
	if err != nil || audio.Transcript != "bom dia\faté sexta" || len(audio.PartStarts) != 2 || audio.Model != "asr.gguf" || audio.Revision != Revision {
		t.Fatalf("unexpected audio %+v (err %v)", audio, err)
	}
	if last := len(reported) - 2; last < 0 || reported[last] != 40*time.Second || reported[last+1] != 40*time.Second {
		t.Errorf("expected progress to end at 40s of 40s, got %v", reported)
	}
	if _, err := listener.Listen(context.Background(), "a", []byte("curto"), waiting); err != nil || loads != 1 {
		t.Errorf("expected one load for two audios, got %d (err %v)", loads, err)
	}
	if err := listener.Close(); err != nil || !model.Closed {
		t.Errorf("expected the model freed (err %v)", err)
	}
}

func TestListenStopsAtAModelFailure(t *testing.T) {
	loads := 0
	failure := errors.New("out of memory")
	listener := testListener(&testfakes.FakeTranscriber{FailWith: failure}, &loads)
	if _, err := listener.Listen(context.Background(), "a", []byte("curto"), event.Audio{}); !errors.Is(err, failure) {
		t.Fatalf("expected %v, got %v", failure, err)
	}
}
