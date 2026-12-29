package cli

import (
	"context"
	"fmt"

	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/procctl"
	"github.com/chipskein/cade/internal/storage"
)

var withoutVectorNoun = nounForms{"evento sem vetor", "eventos sem vetor", "event without a vector", "events without a vector"}

// runSyncEmbed computes the vectors a sync could not bring: `cade sync embed`.
func runSyncEmbed(ctx context.Context, env commandEnv, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf(env.language.pick("cade sync embed não recebe argumentos, recebido %q", "cade sync embed takes no arguments, got %q"), args)
	}
	return env.withSync(ctx, env.openStore, func(job syncJob) error { return env.embedReceived(ctx, job) })
}

// embedReceived embeds what arrived without a vector this database can use:
// the other computer has another model, or a secret was masked here. Until
// then `ask` finds those events by their words only.
func (env commandEnv) embedReceived(ctx context.Context, job syncJob) error {
	missing, index, err := missingVectors(ctx, job.store)
	if err != nil || missing == 0 {
		return err
	}
	if err := env.checkEmbeddingModel(ctx, job.cfg, job.store); err != nil {
		return err
	}
	embedder, err := env.toolkit.LoadEmbedder(job.cfg.Embedding, env.logger)
	if err != nil {
		return err
	}
	defer embedder.Close()
	status := statusLine{out: env.stderr, interactive: env.toolkit.StderrIsTerminal}
	pipeline := ingest.NewPipeline(job.store, embedder, job.cfg.Embedding.DocumentPrefix, env.logger)
	done, err := pipeline.EmbedMissing(ctx, index, reindexProgress(&status, env.language))
	status.clear()
	if err != nil {
		fmt.Fprintln(env.stderr, env.language.pick("Continue o cálculo dos vetores com `cade sync embed`.", "Go on computing the vectors with `cade sync embed`."))
		return err
	}
	fmt.Fprintf(env.stdout, env.language.pick("vetores calculados: %s.\n", "vectors computed: %s.\n"), env.language.count(done, eventNoun))
	return nil
}

// missingVectors counts the events a finished index should have and does not;
// one being rebuilt is `cade reindex`'s to finish.
func missingVectors(ctx context.Context, store storage.EventStore) (int, storage.EmbeddingIndex, error) {
	index, supported := store.(storage.EmbeddingIndex)
	if !supported {
		return 0, nil, nil
	}
	pending, err := index.ReindexPending(ctx)
	if err != nil || pending {
		return 0, index, err
	}
	missing, err := index.CountEventsWithoutEmbedding(ctx)
	return missing, index, err
}

// embedInBackground lets the caller go: its ssh would otherwise wait for the
// model of this computer.
func (env commandEnv) embedInBackground() error {
	tools := env.toolkit.IngestRuns
	_, err := tools.Processes.StartDetached(procctl.DetachedCommand{
		Args: []string{"--config", env.configPath, syncCommand, syncEmbedCommand}, LogPath: tools.LogPath})
	return err
}
