package cli

import (
	"context"
	"fmt"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/ingest/videoplan"
	"github.com/chipskein/cade/internal/storage"
)

// Videos get a line of their own after the images or the audios (#60), and only
// when there are some: most people have none.
var (
	redescribedVideoNoun   = nounForms{"vídeo descrito de novo", "vídeos descritos de novo", "video described again", "videos described again"}
	retranscribedVideoNoun = nounForms{"vídeo transcrito de novo", "vídeos transcritos de novo", "video transcribed again", "videos transcribed again"}
)

// describeStoredVideosAgain redoes the pictures another model or prompt
// version described, part of `cade reindex --captions`.
func (env commandEnv) describeStoredVideosAgain(ctx context.Context, cfg config.Config, store storage.EventStore) error {
	planner, err := env.videoPlanner(cfg, store)
	if err != nil {
		return err
	}
	outdated, err := store.(storage.VideoIndex).OutdatedVideos(ctx, cfg.Generation.ModelName(), imagecaption.PromptVersion)
	if err != nil {
		return err
	}
	return env.readVideosAgain(ctx, cfg, store, outdated, videoRewrite{
		noun: redescribedVideoNoun, model: cfg.Generation.ModelName(), progress: env.language.pick("Descrevendo de novo: %s vídeos", "Describing again: %s videos"),
		open: func(status *statusLine) (videoAgain, func() error) {
			describer := imagecaption.NewFrameDescriber(func() (imagecaption.ClosableDescriber, error) {
				status.show(env.language.pick("Carregando modelo de visão…", "Loading vision model…"))
				return env.describerLoader(cfg)()
			}, cfg.Generation.ModelName(), env.logger)
			return env.videoAgain(planner, planner.Frames(describer)), describer.Close
		},
	})
}

// transcribeStoredVideosAgain redoes the sound of videos, part of `cade reindex
// --transcripts`.
func (env commandEnv) transcribeStoredVideosAgain(ctx context.Context, cfg config.Config, store storage.EventStore, videos []event.Event) error {
	planner, err := env.videoPlanner(cfg, store)
	if err != nil {
		return err
	}
	return env.readVideosAgain(ctx, cfg, store, videos, videoRewrite{
		noun: retranscribedVideoNoun, model: cfg.Audio.ModelName(), progress: env.language.pick("Transcrevendo de novo: %s vídeos", "Transcribing again: %s videos"),
		open: func(status *statusLine) (videoAgain, func() error) {
			listener := env.audioListener(cfg)
			listener.WithModelLoading(func() { status.show(env.language.pick("Carregando modelo de fala…", "Loading speech model…")) })
			return env.videoAgain(planner, planner.Speech(listener)), listener.Close
		},
	})
}

// videoAgain reads one stored video again, or says its file is gone or changed.
type videoAgain func(ctx context.Context, stored event.Event) (event.Event, bool, error)

func (env commandEnv) videoAgain(planner *videoplan.Planner, track videoplan.Track) videoAgain {
	return func(ctx context.Context, stored event.Event) (event.Event, bool, error) {
		return planner.Again(ctx, env.toolkit.RootFS, stored, track)
	}
}

// videoRewrite is one track read again from many videos; open returns what
// frees its model.
type videoRewrite struct {
	noun     nounForms
	model    string
	progress string
	open     func(status *statusLine) (videoAgain, func() error)
}

func (env commandEnv) readVideosAgain(ctx context.Context, cfg config.Config, store storage.EventStore, videos []event.Event, rewrite videoRewrite) error {
	if len(videos) == 0 {
		return nil
	}
	batch := func(ctx context.Context, batch []event.Event, status *statusLine, progress func(done int)) ([]event.Event, error) {
		again, closeModel := rewrite.open(status)
		updated, err := readBatchAgain(ctx, batch, again, progress)
		if closeErr := closeModel(); err == nil {
			err = closeErr
		}
		return updated, err
	}
	tally, err := env.rewriteInBatches(ctx, cfg, store, videos, modelRewrite{batchSize: cfg.Ingest.MaxVideosPerRun, progress: rewrite.progress, batch: batch})
	fmt.Fprintln(env.stdout, rewriteLine(tally, rewrite.noun, skippedAudioNoun, rewrite.model, env.language))
	return err
}

func readBatchAgain(ctx context.Context, batch []event.Event, again videoAgain, progress func(done int)) ([]event.Event, error) {
	var updated []event.Event
	for i, stored := range batch {
		read, ok, err := again(ctx, stored)
		if err != nil {
			return updated, err
		}
		if ok {
			updated = append(updated, read)
		}
		progress(i + 1)
	}
	return updated, nil
}

// splitVideos separates the videos, whose sound is transcribed like an audio's.
func splitVideos(events []event.Event) (videos, others []event.Event) {
	for _, ev := range events {
		if ev.Video().Status == event.VideoNone {
			others = append(others, ev)
			continue
		}
		videos = append(videos, ev)
	}
	return videos, others
}
