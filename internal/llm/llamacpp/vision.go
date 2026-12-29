package llamacpp

/*
#cgo CFLAGS: -I${SRCDIR}/../../../third_party/llama.cpp/tools/mtmd
#include <stdlib.h>
#include "mtmd.h"
#include "mtmd-helper.h"

static void cade_discard_vision_log(enum ggml_log_level level, const char * text, void * user_data) {
	(void)level; (void)text; (void)user_data;
}

// The helper logs each image it encodes to stdout; it also silences mtmd.
static struct mtmd_context * cade_load_projector(const char * path, const struct llama_model * model, bool use_gpu, int threads) {
	mtmd_helper_log_set(cade_discard_vision_log, NULL);
	struct mtmd_context_params params = mtmd_context_params_default();
	params.use_gpu = use_gpu;
	params.n_threads = threads;
	params.print_timings = false;
	params.warmup = false;
	return mtmd_init_from_file(path, model, params);
}
*/
import "C"

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"
)

// VisionProjector is the image or audio encoder (the GGUF "mmproj" file)
// paired with a generator's model, through llama.cpp's mtmd library. Only
// describing images and transcribing audio load it; `ask` never does, so its ~0.7 GB stays out of the
// answer's memory budget.
type VisionProjector struct {
	ctx *C.struct_mtmd_context
}

// LoadVisionProjector opens path for the model generator runs; the pair must
// come from the same release (Qwen3.5-2B with its own mmproj). Call Close
// before closing the generator.
//
//	projector, err := llamacpp.LoadVisionProjector(generator, "mmproj-Qwen3.5-2B-F16.gguf", true)
func LoadVisionProjector(generator *Generator, path string, useGPU bool) (*VisionProjector, error) {
	generator.mu.Lock()
	defer generator.mu.Unlock()
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	threads := C.int(threadCount(0, runtime.NumCPU()))
	ctx := C.cade_load_projector(cPath, generator.loaded.model, C.bool(useGPU), threads)
	if ctx == nil {
		if _, statErr := os.Stat(path); statErr != nil {
			return nil, fmt.Errorf("load vision projector %q: file missing: %w", path, statErr)
		}
		return nil, fmt.Errorf(
			"load vision projector %q: not an mmproj GGUF, or made for another model (generation model %q; the mmproj must come from the same release)",
			path, filepath.Base(generator.modelPath),
		)
	}
	return &VisionProjector{ctx: ctx}, nil
}

// SupportsImages reports whether the projector encodes images (an mmproj
// may carry only audio).
func (p *VisionProjector) SupportsImages() bool {
	return bool(C.mtmd_support_vision(p.ctx))
}

// SupportsAudio reports whether the projector encodes audio.
func (p *VisionProjector) SupportsAudio() bool {
	return bool(C.mtmd_support_audio(p.ctx))
}

// AudioSampleRate is the rate in Hz the projector expects of its samples.
func (p *VisionProjector) AudioSampleRate() int {
	return int(C.mtmd_get_audio_sample_rate(p.ctx))
}

// Close frees the projector.
func (p *VisionProjector) Close() error {
	C.mtmd_free(p.ctx)
	return nil
}
