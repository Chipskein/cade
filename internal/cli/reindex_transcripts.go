package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest/audioplan"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/transcription"
)

// transcribeStoredAgain redoes the transcripts another speech model, or
// another revision of how cade cuts the audio, wrote: `cade reindex
// --transcripts`, in batches of ingest.max_audios_per_run.
func (env commandEnv) transcribeStoredAgain(ctx context.Context) error {
	return env.withStore(ctx, func(cfg config.Config, store storage.EventStore) error {
		index, supported := store.(storage.AudioTranscriptIndex)
		if !supported {
			return errors.New(env.language.pick("este banco não guarda transcrições de áudios", "this database does not keep audio transcripts"))
		}
		if err := env.checkEmbeddingModel(ctx, cfg, store); err != nil {
			return err
		}
		outdated, err := index.OutdatedAudios(ctx, cfg.Audio.ModelName(), transcription.Revision)
		if err != nil {
			return err
		}
		videos, audios := splitVideos(outdated)
		tally, err := env.rewriteInBatches(ctx, cfg, store, audios, env.transcriptRewrite(cfg))
		fmt.Fprintln(env.stdout, rewriteLine(tally, retranscribedNoun, skippedAudioNoun, cfg.Audio.ModelName(), env.language))
		if err != nil {
			return err
		}
		return env.transcribeStoredVideosAgain(ctx, cfg, store, videos)
	})
}

var (
	retranscribedNoun = nounForms{"áudio transcrito de novo", "áudios transcritos de novo", "audio transcribed again", "audios transcribed again"}
	skippedAudioNoun  = nounForms{"pulado", "pulados", "skipped", "skipped"}
)

func (env commandEnv) transcriptRewrite(cfg config.Config) modelRewrite {
	return modelRewrite{
		batchSize: cfg.Ingest.MaxAudiosPerRun,
		progress:  env.language.pick("Transcrevendo de novo: %s áudios", "Transcribing again: %s audios"),
		batch: func(ctx context.Context, batch []event.Event, status *statusLine, progress func(done int)) ([]event.Event, error) {
			return env.transcribeBatch(ctx, cfg, batch, status, progress)
		},
	}
}

// transcribeBatch transcribes batch with the speech model, freed on return.
func (env commandEnv) transcribeBatch(ctx context.Context, cfg config.Config, batch []event.Event, status *statusLine, progress func(done int)) ([]event.Event, error) {
	listener := env.audioListener(cfg)
	listener.WithModelLoading(func() { status.show(env.language.pick("Carregando modelo de fala…", "Loading speech model…")) })
	defer listener.Close()
	var updated []event.Event
	for i, stored := range batch {
		transcribed, ok, err := audioplan.TranscribeAgain(ctx, env.toolkit.RootFS, listener, stored)
		if err != nil {
			return updated, err
		}
		if ok {
			updated = append(updated, transcribed)
		}
		progress(i + 1)
	}
	return updated, listener.Close()
}
