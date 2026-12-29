package llamacpp

import (
	"context"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/llm"
)

// evidenceQuestion is long enough to be read in several batches.
var evidenceQuestion = []llm.ChatMessage{
	{Role: llm.RoleSystem, Content: "Responda em duas frases, só com o que está nas evidências."},
	{Role: llm.RoleUser, Content: strings.Repeat("Carla: o CEP da transportadora mudou e a sincronização falha. ", 40) + "Qual o problema?"},
}

func generateForTest(t *testing.T, generator *Generator, messages []llm.ChatMessage) string {
	t.Helper()
	reply, err := generator.Generate(context.Background(), messages, 48, llm.GenerationProgress{})
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

// A generator kept loaded must answer as one just loaded (#109).
func TestForgetPromptAnswersLikeANewGenerator(t *testing.T) {
	fresh := generateForTest(t, loadTestGenerator(t, 4096), evidenceQuestion)
	used := loadTestGenerator(t, 4096)
	generateForTest(t, used, capitalQuestion)
	generateForTest(t, used, evidenceQuestion[:1])
	used.ForgetPrompt()
	if reply := generateForTest(t, used, evidenceQuestion); reply != fresh {
		t.Fatalf("expected the reply of a new generator %q, got %q", fresh, reply)
	}
}
