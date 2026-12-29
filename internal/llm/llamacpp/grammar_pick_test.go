package llamacpp

import (
	"context"
	"testing"

	"github.com/chipskein/cade/internal/llm"
)

// slowGrammarReply is GenerateStructured checking the whole vocabulary at
// every token, as llama.cpp's sampler does.
func slowGrammarReply(t *testing.T, generator *Generator, messages []llm.ChatMessage, maxTokens int, grammar string) string {
	t.Helper()
	sampler, err := generator.newGrammarSampler(grammar)
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := generator.promptTokens(messages, maxTokens)
	if err != nil {
		t.Fatal(err)
	}
	if err := generator.ingestPrompt(context.Background(), tokens, llm.GenerationProgress{}); err != nil {
		t.Fatal(err)
	}
	reply, err := generator.sampleReply(context.Background(), generator.pickWith(sampler), maxTokens, llm.GenerationProgress{})
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

// The second grammar refuses what the model wants to say ("Paris"), so both
// the shortcut and its fallback are compared.
func TestStructuredReplyMatchesTheFullGrammarCheck(t *testing.T) {
	generator := loadTestGenerator(t, 2048)
	for name, grammar := range map[string]string{
		"allowed": `root ::= "Paris" | "London"`,
		"refused": `root ::= "{\"city\": \"" [A-Z] [a-z]+ "\"}"`,
	} {
		want := slowGrammarReply(t, generator, capitalQuestion, 24, grammar)
		got, err := generator.GenerateStructured(context.Background(), capitalQuestion, 24, grammar)
		if err != nil || got != want || want == "" {
			t.Errorf("%s: GenerateStructured = %q (err %v), want the full check's %q", name, got, err, want)
		}
	}
}
