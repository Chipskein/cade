package llamacpp

/*
#cgo CFLAGS: -I${SRCDIR}/../../../third_party/llama.cpp/tools/mtmd
#include "mtmd.h"
*/
import "C"

import (
	"context"
	"fmt"
	"unsafe"

	"github.com/chipskein/cade/internal/llm"
)

// rgbBytesPerPixel is the layout of llm.RGBImage, which mtmd_bitmap_init
// expects too.
const rgbBytesPerPixel = 3

// ImageDescriber is a generator with its vision projector: only `ingest`
// loads it, and frees it before the embedder loads, so the two never add
// up in memory (phase 19).
type ImageDescriber struct {
	generator *Generator
	projector *VisionProjector
}

var _ llm.ImageDescriber = (*ImageDescriber)(nil)

// LoadImageDescriber loads the chat model and its mmproj; both must come
// from the same release. Call Close to release them.
//
//	describer, err := llamacpp.LoadImageDescriber(llamacpp.ModelOptions{Path: "Qwen3.5-2B-Q4_K_M.gguf", ContextTokens: 4096}, "mmproj-Qwen3.5-2B-F16.gguf")
func LoadImageDescriber(opts ModelOptions, projectorPath string) (*ImageDescriber, error) {
	generator, err := LoadGenerator(opts)
	if err != nil {
		return nil, err
	}
	projector, err := loadImageProjector(generator, projectorPath, opts.GPULayers != 0)
	if err != nil {
		generator.Close()
		return nil, err
	}
	return &ImageDescriber{generator: generator, projector: projector}, nil
}

func loadImageProjector(generator *Generator, path string, useGPU bool) (*VisionProjector, error) {
	projector, err := LoadVisionProjector(generator, path, useGPU)
	if err != nil {
		return nil, err
	}
	if !projector.SupportsImages() {
		projector.Close()
		return nil, fmt.Errorf("vision projector %q encodes no images; expected the image mmproj of the generation model", path)
	}
	return projector, nil
}

// DescribeImage replies to instructions about image, sampling greedily.
// The image goes before the instructions in one user turn.
func (d *ImageDescriber) DescribeImage(ctx context.Context, image llm.RGBImage, instructions string, maxTokens int) (string, error) {
	if err := checkRGBImage(image); err != nil {
		return "", err
	}
	// mtmd_bitmap_init copies the pixels, so no Go memory is kept by C.
	bitmap := C.mtmd_bitmap_init(C.uint32_t(image.Width), C.uint32_t(image.Height), (*C.uchar)(unsafe.Pointer(&image.Pixels[0])))
	defer C.mtmd_bitmap_free(bitmap)
	reply, err := replyToMedia(ctx, d.generator, d.projector, mediaPrompt{bitmap: bitmap, instructions: instructions, maxTokens: maxTokens})
	if err != nil {
		return "", fmt.Errorf("describe a %dx%d image: %w", image.Width, image.Height, err)
	}
	return reply, nil
}

func checkRGBImage(image llm.RGBImage) error {
	if image.Width <= 0 || image.Height <= 0 || len(image.Pixels) != image.Width*image.Height*rgbBytesPerPixel {
		return fmt.Errorf("image of %dx%d with %d bytes: expected a positive size and %d bytes per pixel",
			image.Width, image.Height, len(image.Pixels), rgbBytesPerPixel)
	}
	return nil
}

// Close frees the projector, then the generator it was made for.
func (d *ImageDescriber) Close() error {
	d.projector.Close()
	return d.generator.Close()
}
