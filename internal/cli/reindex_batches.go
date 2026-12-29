package cli

import (
	"context"
	"fmt"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/storage"
)

// modelRewrite redoes the text a model wrote for stored events: image
// descriptions (`reindex --captions`) or transcripts (`--transcripts`).
type modelRewrite struct {
	batchSize int
	// progress words a progress bar: "Descrevendo de novo: 3/120 (2%) imagens".
	progress string
	// batch returns the events with their new text, without the ones whose
	// file is gone or changed, and frees its model before returning.
	batch func(ctx context.Context, batch []event.Event, status *statusLine, progress func(done int)) ([]event.Event, error)
}

// rewriteTally counts a modelRewrite.
type rewriteTally struct {
	rewritten int
	skipped   int
}

// rewriteInBatches stores each batch before the next, so an interrupted run
// resumes, and loads the embedder only after the batch's model is freed, so
// the two never add up in memory.
func (env commandEnv) rewriteInBatches(ctx context.Context, cfg config.Config, store storage.EventStore, outdated []event.Event, rewrite modelRewrite) (rewriteTally, error) {
	var tally rewriteTally
	status := statusLine{out: env.stderr, interactive: env.toolkit.StderrIsTerminal}
	defer status.clear()
	tracker := newETATracker(env.toolkit.Now, etaWindow)
	batchSize := max(rewrite.batchSize, 1)
	for start := 0; start < len(outdated); start += batchSize {
		batch := outdated[start:min(start+batchSize, len(outdated))]
		updated, err := rewrite.batch(ctx, batch, &status, rewriteProgress(&status, tracker, rewrite.progress, start, len(outdated)))
		tally.skipped += len(batch) - len(updated)
		if err != nil {
			return tally, err
		}
		if err := env.storeRewritten(ctx, cfg, store, updated); err != nil {
			return tally, err
		}
		tally.rewritten += len(updated)
	}
	return tally, nil
}

// rewriteProgress shows the progress of a batch starting at offset; tracker
// spans the whole run so its moving average is not reset at each batch.
func rewriteProgress(status *statusLine, tracker *etaTracker, wording string, offset, total int) func(done int) {
	return func(done int) {
		tracker.advance()
		done += offset
		status.show(fmt.Sprintf(wording, progressBar(done, total)) + etaSuffix(tracker, total-done))
	}
}

// storeRewritten embeds and stores the new texts, with the embedder loaded
// only for them.
func (env commandEnv) storeRewritten(ctx context.Context, cfg config.Config, store storage.EventStore, updated []event.Event) error {
	if len(updated) == 0 {
		return nil
	}
	embedder, err := env.toolkit.LoadEmbedder(cfg.Embedding, env.logger)
	if err != nil {
		return err
	}
	defer embedder.Close()
	pipeline := ingest.NewPipeline(store, embedder, cfg.Embedding.DocumentPrefix, env.logger).WithRedaction(cfg.Ingest.Redact)
	for _, ev := range updated {
		if err := pipeline.ReplaceStored(ctx, ev); err != nil {
			return err
		}
	}
	return store.EraseReplacedWords(ctx)
}

// rewriteLine is "3 imagens descritas de novo com M (1 pulada: …)".
func rewriteLine(tally rewriteTally, rewritten, skipped nounForms, model string, language Language) string {
	line := fmt.Sprintf(language.pick("%s com %s", "%s with %s"), language.count(tally.rewritten, rewritten), model)
	if tally.skipped == 0 {
		return line + "."
	}
	return line + fmt.Sprintf(language.pick(" (%s: o arquivo sumiu ou mudou; o próximo `cade ingest file` cuida dele).",
		" (%s: the file is gone or changed; the next `cade ingest file` handles it)."), language.count(tally.skipped, skipped))
}
