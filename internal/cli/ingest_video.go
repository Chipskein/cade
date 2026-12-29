package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"time"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/framesample"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/ingest/videoplan"
	"github.com/chipskein/cade/internal/ingestrun"
	"github.com/chipskein/cade/internal/rag"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/transcription"
)

// videoStage reads the videos of the file jobs (#60) while another stage has
// its model loaded: the pictures with the images, the sound with the audios.
// Without videos to read its directories are empty.
type videoStage struct {
	env         commandEnv
	planner     *videoplan.Planner
	directories []videoplan.Directory
	readings    ingest.VideoReadings
}

func (env commandEnv) newVideoStage(cfg config.Config, store storage.EventStore, plan ingestPlan) (*videoStage, error) {
	stage := &videoStage{env: env, readings: plan.readings.Videos}
	roots := env.imageRoots(plan.jobs)
	if !cfg.Sources.Video || len(roots) == 0 {
		return stage, nil
	}
	planner, err := env.videoPlanner(cfg, store)
	if err != nil {
		return nil, err
	}
	stage.planner = planner
	for _, root := range roots {
		files, err := fs.Sub(env.toolkit.RootFS, rootfs.Name(root))
		if err != nil {
			return nil, fmt.Errorf("open directory %q: %w", root, err)
		}
		stage.directories = append(stage.directories, videoplan.Directory{Files: files, Root: root, Options: filesource.OptionsFor(cfg.Sources, nil)})
	}
	return stage, nil
}

func (env commandEnv) videoPlanner(cfg config.Config, store storage.EventStore) (*videoplan.Planner, error) {
	index, supported := store.(videoplan.Store)
	if !supported {
		return nil, errors.New(env.language.pick("este banco não guarda o que foi lido de vídeos", "this database does not keep what was read from videos"))
	}
	return videoplan.NewPlanner(index, env.toolkit.VideoReader, videoSettings(cfg), env.logger), nil
}

func videoSettings(cfg config.Config) videoplan.Settings {
	limits := cfg.Ingest.VideoLimits
	return videoplan.Settings{MaxBytes: limits.MaxVideoBytes, MaxDuration: limits.MaxVideoDuration(), MaxPerRun: limits.MaxVideosPerRun,
		Budget: framesample.Budget{PerMinute: limits.VideoFramesPerMinute, MaxPerVideo: limits.MaxFramesPerVideo}}
}

// describeFrames uses the model of images, loading it only if a video needs it.
func (s *videoStage) describeFrames(ctx context.Context, images *imagecaption.Planner) error {
	if len(s.directories) == 0 {
		return nil
	}
	track := s.planner.Frames(images.FrameDescriber())
	line, err := s.newProgress(ctx, track, ingestrun.StageDescribingVideos)
	if err != nil {
		return err
	}
	defer line.status.clear()
	images.WithModelLoading(func() { line.show(s.env.language.pick("Carregando modelo de visão…", "Loading vision model…")) })
	track.WithProgress(func(done, total int) {
		line.show(fmt.Sprintf(s.env.language.pick("Descrevendo vídeos: %s · quadro %d de %d", "Describing videos: %s · picture %d of %d"), line.position(), done, total))
	})
	return s.plan(ctx, track)
}

// transcribe uses the speech model of listener, likewise.
func (s *videoStage) transcribe(ctx context.Context, listener *transcription.Listener) error {
	if len(s.directories) == 0 {
		return nil
	}
	track := s.planner.Speech(listener)
	line, err := s.newProgress(ctx, track, ingestrun.StageTranscribingVideos)
	if err != nil {
		return err
	}
	defer line.status.clear()
	listener.WithModelLoading(func() { line.show(s.env.language.pick("Carregando modelo de fala…", "Loading speech model…")) })
	pace := audioPace{now: s.env.toolkit.Now}
	listener.WithProgress(func(done, length time.Duration) {
		pace.advance(done)
		line.show(fmt.Sprintf(s.env.language.pick("Transcrevendo vídeos: %s · %s de %s", "Transcribing videos: %s · %s of %s"),
			line.position(), rag.Clock(done), rag.Clock(length)) + pace.suffix(length))
	})
	return s.plan(ctx, track)
}

func (s *videoStage) plan(ctx context.Context, track videoplan.Track) error {
	for _, directory := range s.directories {
		if err := s.planner.Plan(ctx, directory, track); err != nil {
			return err
		}
	}
	return nil
}

// finish hands the readings to the file collectors and reports.
func (s *videoStage) finish() {
	if s.planner == nil {
		return
	}
	maps.Copy(s.readings, s.planner.Readings())
	printVideoReport(s.env, s.planner.Tally())
}

// videoProgress shows which video of total a stage is at.
type videoProgress struct {
	env     commandEnv
	stage   ingestrun.Stage
	status  *statusLine
	planner *videoplan.Planner
	// before is how many were planned when the stage started.
	before int
	total  int
}

func (s *videoStage) newProgress(ctx context.Context, track videoplan.Track, stage ingestrun.Stage) (*videoProgress, error) {
	line := &videoProgress{env: s.env, stage: stage, status: &statusLine{out: s.env.stderr, interactive: s.env.toolkit.StderrIsTerminal},
		planner: s.planner, before: s.planner.Planned()}
	for _, directory := range s.directories {
		found, err := s.planner.CountUnsettled(ctx, directory, track)
		if err != nil {
			return nil, err
		}
		line.total += found
	}
	return line, nil
}

func (p *videoProgress) show(line string) {
	p.status.show(line)
	p.env.ingestRun.update(p.stage, func() string { return line })
}

// position is "1/5 (20%)", the videos done.
func (p *videoProgress) position() string {
	return progressBar(p.planner.Planned()-p.before, p.total)
}

// readVideoNoun is a counted phrase of the video report, masculine for "vídeos".
var readVideoNoun = nounForms{"lido", "lidos", "read", "read"}

// printVideoReport prints the tally when there was anything to do, and how to
// go on when videos were left for later.
func printVideoReport(env commandEnv, tally videoplan.Tally) {
	if tally == (videoplan.Tally{}) {
		return
	}
	language := env.language
	fmt.Fprintf(env.stdout, "%-8s %s, %s, %s, %s\n", language.pick("vídeos", "videos"), language.count(tally.Read, readVideoNoun),
		language.count(tally.Reused, reusedAudioNoun), language.count(tally.Pending, pendingNoun), language.count(tally.Unreadable, unreadableNoun))
	if tally.Pending > 0 {
		fmt.Fprintln(env.stdout, language.pick("         os vídeos para depois são lidos nas próximas execuções de `cade ingest file`",
			"         videos left for later are read by the next runs of `cade ingest file`"))
	}
}
