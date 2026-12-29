package llamacpp

/*
#cgo CFLAGS: -I${SRCDIR}/../../../third_party/llama.cpp/tools/mtmd
#include "mtmd.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"unsafe"

	"github.com/chipskein/cade/internal/llm"
)

// AudioTranscriber is a speech model with its audio encoder (#59): only
// `ingest` and `reindex` load it, and free it before the embedder loads.
type AudioTranscriber struct {
	generator *Generator
	projector *VisionProjector
}

var _ llm.Transcriber = (*AudioTranscriber)(nil)

// LoadAudioTranscriber loads a speech model and its mmproj; both must come
// from the same release. Call Close to release them.
//
//	transcriber, err := llamacpp.LoadAudioTranscriber(llamacpp.ModelOptions{Path: "Qwen3-ASR-1.7B-Q8_0.gguf", ContextTokens: 2048}, "mmproj-Qwen3-ASR-1.7B-Q8_0.gguf")
func LoadAudioTranscriber(opts ModelOptions, projectorPath string) (*AudioTranscriber, error) {
	generator, err := LoadGenerator(opts)
	if err != nil {
		return nil, err
	}
	projector, err := loadAudioProjector(generator, projectorPath, opts.GPULayers != 0)
	if err != nil {
		generator.Close()
		return nil, err
	}
	return &AudioTranscriber{generator: generator, projector: projector}, nil
}

func loadAudioProjector(generator *Generator, path string, useGPU bool) (*VisionProjector, error) {
	projector, err := LoadVisionProjector(generator, path, useGPU)
	if err != nil {
		return nil, err
	}
	if !projector.SupportsAudio() {
		projector.Close()
		return nil, fmt.Errorf("projector %q encodes no audio; expected the mmproj of the speech model", path)
	}
	if rate := projector.AudioSampleRate(); rate != llm.AudioSampleRate {
		projector.Close()
		return nil, fmt.Errorf("projector %q takes audio at %d Hz, expected %d Hz", path, rate, llm.AudioSampleRate)
	}
	return projector, nil
}

// TranscribeAudio replies with what the model heard in samples. A speech
// model needs no instructions: the audio is the whole user turn.
func (t *AudioTranscriber) TranscribeAudio(ctx context.Context, samples []float32, maxTokens int) (string, error) {
	if len(samples) == 0 {
		return "", errors.New("audio of 0 samples, expected at least one")
	}
	// mtmd_bitmap_init_from_audio copies the samples.
	bitmap := C.mtmd_bitmap_init_from_audio(C.size_t(len(samples)), (*C.float)(unsafe.Pointer(&samples[0])))
	defer C.mtmd_bitmap_free(bitmap)
	reply, err := replyToMedia(ctx, t.generator, t.projector, mediaPrompt{bitmap: bitmap, maxTokens: maxTokens})
	if err != nil {
		return "", fmt.Errorf("transcribe %d samples of audio: %w", len(samples), err)
	}
	return reply, nil
}

// Close frees the projector, then the generator it was made for.
func (t *AudioTranscriber) Close() error {
	t.projector.Close()
	return t.generator.Close()
}
