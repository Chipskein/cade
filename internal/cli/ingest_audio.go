package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"time"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/ingest/audioplan"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/ingestrun"
	"github.com/chipskein/cade/internal/rag"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/transcription"
)

// transcribeAudios plans the audios of the file jobs into plan.readings (#59),
// after the vision model is freed and before the embedder loads. The speech
// model loads only if one needs transcribing, and serves the videos too (#60).
func (env commandEnv) transcribeAudios(ctx context.Context, cfg config.Config, store storage.EventStore, plan ingestPlan, videos *videoStage) error {
	roots := env.imageRoots(plan.jobs)
	if !cfg.Sources.Audio || len(roots) == 0 {
		return nil
	}
	index, supported := store.(audioplan.Store)
	if !supported {
		return errors.New(env.language.pick("este banco não guarda transcrições de áudios", "this database does not keep audio transcripts"))
	}
	listener := env.audioListener(cfg)
	defer listener.Close()
	settings := audioplan.Settings{MaxBytes: cfg.Ingest.MaxAudioBytes, MaxPerRun: cfg.Ingest.MaxAudiosPerRun}
	planner := audioplan.NewPlanner(index, listener, settings, env.logger)
	if err := env.planAudios(ctx, planner, listener, roots, cfg); err != nil {
		return err
	}
	if err := videos.transcribe(ctx, listener); err != nil {
		return err
	}
	maps.Copy(plan.readings.Audios, planner.Readings())
	printAudioReport(env, planner.Tally())
	return listener.Close()
}

// audioListener transcribes with the configured model, paced in gentle runs.
func (env commandEnv) audioListener(cfg config.Config) *transcription.Listener {
	load := func() (transcription.ClosableTranscriber, error) {
		transcriber, err := env.toolkit.LoadTranscriber(cfg.Audio, env.logger)
		if err != nil {
			return nil, err
		}
		return env.ingestRun.paceTranscriber(cfg, transcriber), nil
	}
	return transcription.NewListener(env.toolkit.AudioReader, load, cfg.Audio.ModelName(), cfg.Ingest.MaxAudioDuration(), env.logger)
}

func (env commandEnv) planAudios(ctx context.Context, planner *audioplan.Planner, listener *transcription.Listener, roots []string, cfg config.Config) error {
	total := 0
	count := func(files fs.FS, root string, opts filesource.Options) error {
		found, err := planner.CountUnsettled(ctx, files, root, opts)
		total += found
		return err
	}
	if err := env.eachAudioRoot(roots, cfg, count); err != nil {
		return err
	}
	status := statusLine{out: env.stderr, interactive: env.toolkit.StderrIsTerminal}
	defer status.clear()
	env.showAudioProgress(listener, planner, total, &status)
	return env.eachAudioRoot(roots, cfg, func(files fs.FS, root string, opts filesource.Options) error {
		return planner.PlanDirectory(ctx, files, root, opts)
	})
}

func (env commandEnv) eachAudioRoot(roots []string, cfg config.Config, visit func(files fs.FS, root string, opts filesource.Options) error) error {
	for _, root := range roots {
		files, err := fs.Sub(env.toolkit.RootFS, rootfs.Name(root))
		if err != nil {
			return fmt.Errorf("open directory %q: %w", root, err)
		}
		if err := visit(files, root, filesource.OptionsFor(cfg.Sources, nil)); err != nil {
			return err
		}
	}
	return nil
}

func (env commandEnv) showAudioProgress(listener *transcription.Listener, planner *audioplan.Planner, total int, status *statusLine) {
	show := func(stage ingestrun.Stage, line string) {
		status.show(line)
		env.ingestRun.update(stage, func() string { return line })
	}
	listener.WithModelLoading(func() {
		show(ingestrun.StageLoadingSpeechModel, env.language.pick("Carregando modelo de fala…", "Loading speech model…"))
	})
	pace := audioPace{now: env.toolkit.Now}
	listener.WithProgress(func(done, length time.Duration) {
		pace.advance(done)
		show(ingestrun.StageTranscribingAudios, audioProgressLine(planner.Tally().Done(), total, done, length, env.language)+pace.suffix(length))
	})
}

// audioPace estimates the time left for the current audio: how long the others
// are is known only when their turn comes.
type audioPace struct {
	now     func() time.Time
	started time.Time
	// first is how much was done at started: the first part of an audio also
	// pays for loading the model, so the pace is measured from its end.
	first time.Duration
	done  time.Duration
}

// advance starts over when done does not grow, which is another audio.
func (p *audioPace) advance(done time.Duration) {
	if p.started.IsZero() || done <= p.done {
		p.started, p.first = p.now(), done
	}
	p.done = done
}

func (p *audioPace) suffix(length time.Duration) string {
	if p.done <= p.first || length <= p.done {
		return ""
	}
	left := time.Duration(float64(p.now().Sub(p.started)) * float64(length-p.done) / float64(p.done-p.first))
	if left < time.Second {
		return ""
	}
	return " · ETA " + formatETA(left)
}

// audioProgressLine is "Transcrevendo áudios: 3/20 (15%) · 12:30 de 40:00".
func audioProgressLine(dealtWith, total int, done, length time.Duration, language Language) string {
	return fmt.Sprintf(language.pick("Transcrevendo áudios: %s · %s de %s", "Transcribing audios: %s · %s of %s"),
		progressBar(dealtWith, total), rag.Clock(done), rag.Clock(length))
}

// Counted phrases of the audio report, masculine for "áudios".
var (
	transcribedNoun = nounForms{"transcrito", "transcritos", "transcribed", "transcribed"}
	reusedAudioNoun = nounForms{"reaproveitado", "reaproveitados", "reused", "reused"}
)

// printAudioReport prints the tally when there was anything to do, and how to
// go on when audios were left for later.
func printAudioReport(env commandEnv, tally audioplan.Tally) {
	if tally.Done() == 0 {
		return
	}
	language := env.language
	fmt.Fprintf(env.stdout, "%-8s %s, %s, %s, %s\n", language.pick("áudios", "audios"), language.count(tally.Transcribed, transcribedNoun),
		language.count(tally.Reused, reusedAudioNoun), language.count(tally.Pending, pendingNoun), language.count(tally.Unreadable, unreadableNoun))
	if tally.Pending > 0 {
		fmt.Fprintln(env.stdout, language.pick("         os áudios para depois são transcritos nas próximas execuções de `cade ingest file`",
			"         audios left for later are transcribed by the next runs of `cade ingest file`"))
	}
}
