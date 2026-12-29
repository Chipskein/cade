package benchmarks

import (
	"testing"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/llm/llamacpp"
)

// loadedAskPlanners are the ways a real question is read once the prompt
// state was saved; decoding the whole prompt only happens the first time.
var loadedAskPlanners = []coldAskPlanner{
	{name: "model+state", question: modelReadQuestion, savedState: true},
	{name: "rules", question: rulesReadQuestion},
}

// BenchmarkLoadedAsk is the model work of BenchmarkColdAsk with both models
// already in memory, as a daemon would keep them between questions (#109).
// Each question starts from an empty prompt memory, so its answer is the
// one `cade ask` gives in a process of its own. The memory it reports is
// what the daemon holds while idle.
func BenchmarkLoadedAsk(b *testing.B) {
	for _, planner := range loadedAskPlanners {
		b.Run("planner="+planner.name, func(b *testing.B) { benchmarkLoadedAsk(b, planner) })
	}
}

func benchmarkLoadedAsk(b *testing.B, planner coldAskPlanner) {
	generator := loadGeneratorWithState(b, b.TempDir())
	embedder := loadEmbedder(b)
	topK := config.Defaults().Retrieval.TopK
	ask := func() {
		generator.ForgetPrompt()
		answerFirstToken(b, generator, embedder, planAsk(b, generator, planner.question), topK)
	}
	ask()
	for b.Loop() {
		ask()
	}
	reportMemory(b)
}

// loadGeneratorWithState is loadGenerator keeping prompt states in stateDir.
func loadGeneratorWithState(b *testing.B, stateDir string) *llamacpp.Generator {
	b.Helper()
	generator, err := llamacpp.LoadGenerator(llamacpp.ModelOptions{Path: modelPath(b, generationModelEnv),
		ContextTokens: config.Defaults().Generation.ContextTokens, GPULayers: -1, PromptStateDir: stateDir})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { generator.Close() })
	return generator
}
