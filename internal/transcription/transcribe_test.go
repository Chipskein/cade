package transcription

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/syntheticaudio"
	"github.com/chipskein/cade/internal/testfakes"
)

const testToneHz = 300

func speech(length time.Duration) []float32 {
	return syntheticaudio.Tone(testToneHz, llm.AudioSampleRate, samplesIn(length))
}

func silence(length time.Duration) []float32 {
	return make([]float32, samplesIn(length))
}

func transcribeForTest(t *testing.T, model *testfakes.FakeTranscriber, samples []float32) []Part {
	t.Helper()
	parts, err := Transcribe(context.Background(), &testfakes.FakeAudioStream{Samples: samples}, model, nil)
	if err != nil {
		t.Fatal(err)
	}
	return parts
}

func TestTranscribeCutsAtThePause(t *testing.T) {
	model := &testfakes.FakeTranscriber{Replies: []string{"language Portuguese<asr_text>Bom dia.", "language Portuguese<asr_text>Até sexta."}}
	parts := transcribeForTest(t, model, slices.Concat(speech(24*time.Second), silence(time.Second), speech(15*time.Second)))
	if len(parts) != 2 || parts[0] != (Part{Text: "Bom dia."}) || parts[1].Text != "Até sexta." {
		t.Fatalf("expected two parts, got %+v", parts)
	}
	if start := parts[1].Start; start < 24*time.Second || start > 25*time.Second {
		t.Fatalf("expected the second part to start in the pause at 24 s, got %v", start)
	}
}

func TestTranscribeLosesNoSample(t *testing.T) {
	model := &testfakes.FakeTranscriber{Replies: []string{"a"}}
	samples := speech(95 * time.Second)
	total := len(samples)
	parts := transcribeForTest(t, model, samples)
	heard := 0
	for _, count := range model.Samples {
		if count > samplesIn(maxSegment) {
			t.Errorf("expected segments of at most %v, got %v", maxSegment, lengthOf(count))
		}
		heard += count
	}
	if heard != total || len(parts) < 4 {
		t.Fatalf("expected all %d samples in at least 4 parts, got %d in %d", total, heard, len(parts))
	}
}

func TestTranscribeKeepsSilenceFromTheModel(t *testing.T) {
	model := &testfakes.FakeTranscriber{Replies: []string{"Obrigado por assistir."}}
	parts := transcribeForTest(t, model, silence(5*time.Second))
	if len(parts) != 1 || parts[0].Text != "" || len(model.Samples) != 0 {
		t.Fatalf("expected one part without text and no model call, got %+v after %d calls", parts, len(model.Samples))
	}
}

func TestTranscribeTellsAModelFailureFromABadFile(t *testing.T) {
	failure := errors.New("out of memory")
	_, err := Transcribe(context.Background(), &testfakes.FakeAudioStream{Samples: speech(time.Second)}, &testfakes.FakeTranscriber{FailWith: failure}, nil)
	var modelError ModelError
	if !errors.As(err, &modelError) || !errors.Is(err, failure) {
		t.Fatalf("expected a ModelError with %v, got %v", failure, err)
	}
	_, err = Transcribe(context.Background(), &testfakes.FakeAudioStream{FailWith: failure}, &testfakes.FakeTranscriber{}, nil)
	if err == nil || errors.As(err, &modelError) {
		t.Fatalf("expected a file error, got %v", err)
	}
}

func TestTranscribeStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	progress := func(time.Duration) { cancel() }
	model := &testfakes.FakeTranscriber{Replies: []string{"a"}}
	if _, err := Transcribe(ctx, &testfakes.FakeAudioStream{Samples: speech(90 * time.Second)}, model, progress); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected %v after the first part, got %v", context.Canceled, err)
	}
}

func TestLength(t *testing.T) {
	length, err := Length(context.Background(), &testfakes.FakeAudioStream{Samples: speech(3 * time.Second)}, time.Minute)
	if err != nil || length != 3*time.Second {
		t.Fatalf("expected 3s, got %v (err %v)", length, err)
	}
	if _, err := Length(context.Background(), &testfakes.FakeAudioStream{Samples: speech(3 * time.Second)}, time.Second); !errors.Is(err, ErrTooLong) {
		t.Fatalf("expected %v, got %v", ErrTooLong, err)
	}
}

func TestSpokenText(t *testing.T) {
	for reply, want := range map[string]string{
		"language Portuguese<asr_text>O deploy é sexta.": "O deploy é sexta.",
		"language None<asr_text>":                        "",
		"language Portug":                                "",
		" The deploy is on Friday. ":                     "The deploy is on Friday.",
		"language English<asr_text>one\ftwo":             "one two",
	} {
		if got := spokenText(reply); got != want {
			t.Errorf("spokenText(%q) = %q, expected %q", reply, got, want)
		}
	}
}
