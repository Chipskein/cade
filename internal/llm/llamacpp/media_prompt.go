package llamacpp

/*
#cgo CFLAGS: -I${SRCDIR}/../../../third_party/llama.cpp/tools/mtmd
#include <stdlib.h>
#include <string.h>
#include "mtmd.h"
#include "mtmd-helper.h"

static int32_t cade_tokenize_with_media(mtmd_context * ctx, mtmd_input_chunks * chunks, const char * prompt, const mtmd_bitmap * bitmap) {
	mtmd_input_text text = { prompt, strlen(prompt), true, true };
	const mtmd_bitmap * bitmaps[1] = { bitmap };
	return mtmd_tokenize(ctx, chunks, &text, bitmaps, 1);
}
*/
import "C"

import (
	"context"
	"fmt"
	"strings"
	"unsafe"

	"github.com/chipskein/cade/internal/llm"
)

// mediaPrompt is one image or audio with what to say about it. bitmap is
// mtmd's name for both; the caller frees it.
type mediaPrompt struct {
	bitmap       *C.mtmd_bitmap
	instructions string
	maxTokens    int
}

// replyToMedia replies to prompt, sampling greedily. The media goes before the
// instructions in one user turn.
func replyToMedia(ctx context.Context, g *Generator, projector *VisionProjector, prompt mediaPrompt) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	// The memory now holds media positions the text prompt cache knows
	// nothing about; the next Generate must start from scratch.
	defer g.cache.reset()
	chunks, err := tokenizeWithMedia(g, projector, prompt)
	if err != nil {
		return "", err
	}
	defer C.mtmd_input_chunks_free(chunks)
	if err := evaluateMediaPrompt(ctx, g, projector, chunks, prompt.maxTokens); err != nil {
		return "", err
	}
	sampler := C.llama_sampler_init_greedy()
	defer C.llama_sampler_free(sampler)
	return g.sampleReply(ctx, g.pickWith(sampler), prompt.maxTokens, llm.GenerationProgress{})
}

// tokenizeWithMedia renders the chat prompt with the media marker, which
// mtmd replaces by the media's tokens. The caller frees the chunks.
func tokenizeWithMedia(g *Generator, projector *VisionProjector, prompt mediaPrompt) (*C.mtmd_input_chunks, error) {
	content := strings.TrimSuffix(C.GoString(C.mtmd_default_marker())+"\n"+prompt.instructions, "\n")
	rendered, err := applyChatTemplate(g.loaded.model, []llm.ChatMessage{{Role: llm.RoleUser, Content: content}}, true)
	if err != nil {
		return nil, err
	}
	cPrompt := C.CString(rendered)
	defer C.free(unsafe.Pointer(cPrompt))
	chunks := C.mtmd_input_chunks_init()
	if status := C.cade_tokenize_with_media(projector.ctx, chunks, cPrompt, prompt.bitmap); status != 0 {
		C.mtmd_input_chunks_free(chunks)
		return nil, fmt.Errorf("tokenize the prompt: mtmd status %d (1 = marker count mismatch, 2 = media preprocessing failed)", status)
	}
	return chunks, nil
}

// evaluateMediaPrompt encodes the media and decodes the text around it from
// an empty memory. The prompt ends with text, so the reply's positions
// continue from the last text token (M-RoPE models such as Qwen3.5 give
// an image fewer positions than tokens).
func evaluateMediaPrompt(ctx context.Context, g *Generator, projector *VisionProjector, chunks *C.mtmd_input_chunks, maxTokens int) error {
	tokens := int(C.mtmd_helper_get_n_tokens(chunks))
	if err := g.checkFits(tokens, maxTokens); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	g.loaded.clearMemory()
	var nextPosition C.llama_pos
	status := C.mtmd_helper_eval_chunks(projector.ctx, g.loaded.ctx, chunks, 0, 0, C.int32_t(g.batchSize), C.bool(true), &nextPosition)
	if status != 0 {
		return fmt.Errorf("encode a media prompt of %d tokens: mtmd status %d", tokens, status)
	}
	return nil
}
