package llamacpp

/*
#include <math.h>
#include "llama.h"

// cade_likeliest_token is the token the greedy sampler would pick without a
// grammar: the first of the highest logits after the last decode.
static llama_token cade_likeliest_token(struct llama_context * ctx, const struct llama_vocab * vocab) {
	const float * logits = llama_get_logits_ith(ctx, -1);
	const int32_t count = llama_vocab_n_tokens(vocab);
	llama_token best = 0;
	for (llama_token token = 1; token < count; token++) {
		if (logits[token] > logits[best]) {
			best = token;
		}
	}
	return best;
}

// cade_grammar_allows asks the grammar about one token: it sets the logit
// of a token it refuses to -infinity.
static bool cade_grammar_allows(struct llama_sampler * grammar, llama_token token) {
	llama_token_data candidate = { token, 1.0f, 0.0f };
	llama_token_data_array candidates = { &candidate, 1, -1, false };
	llama_sampler_apply(grammar, &candidates);
	return isfinite(candidate.logit);
}
*/
import "C"

// grammarPosition is where newGrammarSampler puts the grammar in its chain.
const grammarPosition = 0

// pickWithGrammar is llama_sampler_sample for the chain of
// newGrammarSampler, with the same result in less time. Checking the whole
// vocabulary against the grammar takes ~20 ms of CPU per token, more than
// decoding one on a GPU. It is only needed when the grammar refuses the
// likeliest token: otherwise that token is the likeliest allowed (#109).
func (g *Generator) pickWithGrammar(chain *C.struct_llama_sampler) C.llama_token {
	likeliest := C.cade_likeliest_token(g.loaded.ctx, g.loaded.vocab)
	if !C.cade_grammar_allows(C.llama_sampler_chain_get(chain, grammarPosition), likeliest) {
		return C.llama_sampler_sample(chain, g.loaded.ctx, -1)
	}
	C.llama_sampler_accept(chain, likeliest)
	return likeliest
}
