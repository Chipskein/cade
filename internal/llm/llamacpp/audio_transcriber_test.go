package llamacpp

import (
	"context"
	"math"
	"testing"

	"github.com/chipskein/cade/internal/llm"
)

const (
	transcriberContextTokens = 2048
	transcriptionTokens      = 64
	toneHz                   = 440
)

func loadTestTranscriber(t *testing.T) *AudioTranscriber {
	t.Helper()
	opts := ModelOptions{Path: modelPathOrSkip(t, audioModelEnv), ContextTokens: transcriberContextTokens, GPULayers: -1}
	transcriber, err := LoadAudioTranscriber(opts, modelPathOrSkip(t, audioProjectorEnv))
	if err != nil {
		t.Fatalf("load audio transcriber: %v", err)
	}
	t.Cleanup(func() { transcriber.Close() })
	return transcriber
}

// oneSecondTone is audio with no speech in it.
func oneSecondTone() []float32 {
	samples := make([]float32, llm.AudioSampleRate)
	for index := range samples {
		samples[index] = float32(math.Sin(2*math.Pi*toneHz*float64(index)/llm.AudioSampleRate) / 2)
	}
	return samples
}

// Greedy sampling is what lets a stored transcript stand for an audio.
func TestAudioTranscriberIsDeterministic(t *testing.T) {
	transcriber := loadTestTranscriber(t)
	first, err := transcriber.TranscribeAudio(context.Background(), oneSecondTone(), transcriptionTokens)
	if err != nil {
		t.Fatal(err)
	}
	second, err := transcriber.TranscribeAudio(context.Background(), oneSecondTone(), transcriptionTokens)
	if err != nil || first != second {
		t.Fatalf("expected the same reply twice, got %q and %q (err %v)", first, second, err)
	}
}

func TestAudioTranscriberRejectsNoSamples(t *testing.T) {
	if _, err := (&AudioTranscriber{}).TranscribeAudio(context.Background(), nil, transcriptionTokens); err == nil {
		t.Fatal("expected an error for 0 samples")
	}
}

func TestLoadAudioTranscriberRejectsAProjectorWithoutAudio(t *testing.T) {
	opts := ModelOptions{Path: modelPathOrSkip(t, generationModelEnv), ContextTokens: transcriberContextTokens}
	if _, err := LoadAudioTranscriber(opts, modelPathOrSkip(t, visionProjectorEnv)); err == nil {
		t.Fatal("expected an error for a projector that only encodes images")
	}
}
