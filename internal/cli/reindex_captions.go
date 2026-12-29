package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/storage"
)

// recaptionImages describes again the images whose description another
// model or prompt version wrote: `cade reindex --captions`. It works in
// batches of ingest.max_images_per_run, freeing the vision model before
// loading the embedder each time, so the two never add up in memory; an
// interrupted run resumes, since updated images are no longer outdated.
func (env commandEnv) recaptionImages(ctx context.Context) error {
	return env.withStore(ctx, func(cfg config.Config, store storage.EventStore) error {
		index, supported := store.(storage.ImageCaptionIndex)
		if !supported {
			return errors.New(env.language.pick("este banco não guarda descrições de imagens", "this database does not keep image descriptions"))
		}
		if err := env.checkEmbeddingModel(ctx, cfg, store); err != nil {
			return err
		}
		outdated, err := index.OutdatedImages(ctx, cfg.Generation.ModelName(), imagecaption.PromptVersion)
		if err != nil {
			return err
		}
		tally, err := env.rewriteInBatches(ctx, cfg, store, outdated, env.captionRewrite(cfg))
		fmt.Fprintln(env.stdout, rewriteLine(tally, recaptionedNoun, skippedRecaptionNoun, cfg.Generation.ModelName(), env.language))
		if err != nil {
			return err
		}
		return env.describeStoredVideosAgain(ctx, cfg, store)
	})
}

func (env commandEnv) captionRewrite(cfg config.Config) modelRewrite {
	return modelRewrite{
		batchSize: cfg.Ingest.MaxImagesPerRun,
		progress:  env.language.pick("Descrevendo de novo: %s imagens", "Describing again: %s images"),
		batch: func(ctx context.Context, batch []event.Event, status *statusLine, progress func(done int)) ([]event.Event, error) {
			return env.recaptionBatch(ctx, cfg, batch, status, progress)
		},
	}
}

// recaptionBatch describes batch with the vision model, freed on return.
func (env commandEnv) recaptionBatch(ctx context.Context, cfg config.Config, batch []event.Event, status *statusLine, progress func(done int)) ([]event.Event, error) {
	recaptioner := imagecaption.NewRecaptioner(env.toolkit.RootFS, env.describerLoader(cfg), cfg.Generation.ModelName(), env.logger)
	recaptioner.WithModelLoading(func() {
		status.show(env.language.pick("Carregando modelo de visão…", "Loading vision model…"))
	})
	defer recaptioner.Close()
	var updated []event.Event
	for i, stored := range batch {
		recaptioned, ok, err := recaptioner.Recaption(ctx, stored)
		if err != nil {
			return updated, err
		}
		if ok {
			updated = append(updated, recaptioned)
		}
		progress(i + 1)
	}
	return updated, recaptioner.Close()
}

var (
	recaptionedNoun      = nounForms{"imagem descrita de novo", "imagens descritas de novo", "image described again", "images described again"}
	skippedRecaptionNoun = nounForms{"pulada", "puladas", "skipped", "skipped"}
)
