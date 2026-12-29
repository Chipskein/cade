package benchmarks

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/llm/llamacpp"
	"github.com/chipskein/cade/internal/transcription"
)

const (
	speechModelEnv     = "CADE_TEST_AUDIO_MODEL"
	speechProjectorEnv = "CADE_TEST_AUDIO_PROJECTOR"
	// benchAudio is 45 s of speech in English, in two parts.
	benchAudio      = "../../testdata/audio/lecture.mp3"
	benchAudioLimit = 10 * time.Minute
	secondsMetric   = "s/audio-min"
)

func benchListener(b *testing.B) (*transcription.Listener, []byte) {
	b.Helper()
	raw, err := os.ReadFile(benchAudio)
	if err != nil {
		b.Fatal(err)
	}
	settings := config.Defaults().Audio
	load := func() (transcription.ClosableTranscriber, error) {
		opts := llamacpp.ModelOptions{Path: modelPath(b, speechModelEnv), ContextTokens: settings.ContextTokens, GPULayers: -1}
		return llamacpp.LoadAudioTranscriber(opts, modelPath(b, speechProjectorEnv))
	}
	listener := transcription.NewListener(audiofile.DecoderReader{}, load, settings.ModelName(), benchAudioLimit, slog.New(slog.DiscardHandler))
	b.Cleanup(func() { listener.Close() })
	return listener, raw
}

// reportPerMinute turns the benchmark's time into seconds per minute of audio.
func reportPerMinute(b *testing.B, length time.Duration) {
	b.Helper()
	b.ReportMetric(b.Elapsed().Seconds()/float64(b.N)/length.Minutes(), secondsMetric)
}

// BenchmarkInspectAudio is what an audio costs before the model: decoding all
// of it to learn how long it is.
func BenchmarkInspectAudio(b *testing.B) {
	listener, raw := benchListener(b)
	var audio event.Audio
	for b.Loop() {
		inspected, err := listener.Inspect(context.Background(), benchAudio, raw)
		if err != nil || inspected.Status != event.AudioPending {
			b.Fatalf("inspect: %+v, %v", inspected, err)
		}
		audio = inspected
	}
	reportPerMinute(b, audio.Duration)
}

// BenchmarkTranscribeAudio is ingestion's cost per minute of a new audio, with
// the speech model already loaded.
func BenchmarkTranscribeAudio(b *testing.B) {
	listener, raw := benchListener(b)
	audio, err := listener.Inspect(context.Background(), benchAudio, raw)
	if err != nil {
		b.Fatal(err)
	}
	// The first one loads the model.
	if _, err := listener.Listen(context.Background(), benchAudio, raw, audio); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := listener.Listen(context.Background(), benchAudio, raw, audio); err != nil {
			b.Fatal(err)
		}
	}
	reportPerMinute(b, audio.Duration)
}
