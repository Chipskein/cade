package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/ingestrun"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/storage"
)

// The file source's directories hold image files; the Teams source's
// messages show pictures the browser cached.
const (
	fileSourceName  = "file"
	teamsSourceName = "teams"
)

// describeImages is the first stage of `ingest` with images on (phase 19):
// it plans the images of the file jobs into plan.readings, loading the vision
// model only if one needs describing, and frees it before the embedder
// loads, so the two never add up in memory. PDFs are read here too, so their
// scanned pages share the model and the per-run limit (#108), and the pictures
// of the videos, which only share the model (#60).
func (env commandEnv) describeImages(ctx context.Context, cfg config.Config, store storage.EventStore, plan ingestPlan, videos *videoStage) error {
	if !cfg.Sources.Images {
		return env.readPDFs(ctx, cfg, store, plan.jobs, plan.readings.PDFs, nil)
	}
	roots := env.imageRoots(plan.jobs)
	pictures, err := env.teamsPictures(ctx, plan.jobs)
	if err != nil || len(roots)+len(pictures) == 0 {
		return err
	}
	index, supported := store.(imagecaption.Store)
	if !supported {
		return errors.New(env.language.pick("este banco não guarda descrições de imagens", "this database does not keep image descriptions"))
	}
	planner := imagecaption.NewPlanner(index, env.describerLoader(cfg), imageSettings(cfg), env.logger)
	defer planner.Close()
	if err := env.planImages(ctx, planner, imageSet{roots: roots, pictures: pictures}, cfg); err != nil {
		return err
	}
	if err := env.readPDFs(ctx, cfg, store, plan.jobs, plan.readings.PDFs, planner); err != nil {
		return err
	}
	if err := videos.describeFrames(ctx, planner); err != nil {
		return err
	}
	maps.Copy(plan.readings.Captions, planner.Captions())
	printImageReport(env, planner.Tally())
	return planner.Close()
}

// imageRoots are the absolute directories of the file jobs that exist; a
// missing one is reported by its collector, as without images.
func (env commandEnv) imageRoots(jobs []ingestJob) []string {
	var roots []string
	for _, job := range jobs {
		root, err := filepath.Abs(job.target)
		if job.spec.Name != fileSourceName || err != nil {
			continue
		}
		if info, err := fs.Stat(env.toolkit.RootFS, rootfs.Name(root)); err == nil && info.IsDir() {
			roots = append(roots, root)
		}
	}
	return roots
}

// teamsPictures are the cached pictures of the Teams jobs' messages, by
// address.
func (env commandEnv) teamsPictures(ctx context.Context, jobs []ingestJob) (map[string][]byte, error) {
	pictures := map[string][]byte{}
	for _, job := range jobs {
		if job.spec.Name != teamsSourceName {
			continue
		}
		found, err := env.toolkit.TeamsPictures(ctx, job.target)
		if err != nil {
			return nil, err
		}
		maps.Copy(pictures, found)
	}
	return pictures, nil
}

// imageSet is what one run describes: the image files under roots and the
// pictures read from a cache, by address.
type imageSet struct {
	roots    []string
	pictures map[string][]byte
}

func (env commandEnv) planImages(ctx context.Context, planner *imagecaption.Planner, images imageSet, cfg config.Config) error {
	total, err := env.countPendingImages(ctx, planner, images.roots, cfg)
	if err != nil {
		return err
	}
	total += len(images.pictures)
	status := statusLine{out: env.stderr, interactive: env.toolkit.StderrIsTerminal}
	defer status.clear()
	tracker := newETATracker(env.toolkit.Now, etaWindow)
	planner.WithModelLoading(func() {
		line := env.language.pick("Carregando modelo de visão…", "Loading vision model…")
		status.show(line)
		env.ingestRun.update(ingestrun.StageLoadingVisionModel, func() string { return line })
	})
	planner.WithProgress(func(tally imagecaption.Tally) {
		tracker.advance()
		line := imageProgressLine(tally, total, tracker, env.language)
		status.show(line)
		env.ingestRun.update(ingestrun.StageDescribingImages, func() string { return line })
	})
	if err := env.planImageFiles(ctx, planner, images.roots, cfg); err != nil {
		return err
	}
	return planPictures(ctx, planner, images.pictures)
}

func (env commandEnv) planImageFiles(ctx context.Context, planner *imagecaption.Planner, roots []string, cfg config.Config) error {
	for _, root := range roots {
		files, err := fs.Sub(env.toolkit.RootFS, rootfs.Name(root))
		if err != nil {
			return fmt.Errorf("open directory %q: %w", root, err)
		}
		if err := planner.PlanDirectory(ctx, files, root, filesource.OptionsFor(cfg.Sources, nil)); err != nil {
			return err
		}
	}
	return nil
}

// planPictures plans the pictures in address order, so the per-run limit
// always picks the same ones.
func planPictures(ctx context.Context, planner *imagecaption.Planner, pictures map[string][]byte) error {
	for _, url := range slices.Sorted(maps.Keys(pictures)) {
		if err := planner.PlanImageBytes(ctx, url, pictures[url]); err != nil {
			return err
		}
	}
	return nil
}

// countPendingImages is a cheap pre-pass (stat only, no image reads) over
// roots to size the progress bar; budget mirrors the real run's cap so the
// count never claims more than `planImages` will actually attempt.
func (env commandEnv) countPendingImages(ctx context.Context, planner *imagecaption.Planner, roots []string, cfg config.Config) (int, error) {
	budget := cfg.Ingest.MaxImagesPerRun
	total := 0
	for _, root := range roots {
		files, err := fs.Sub(env.toolkit.RootFS, rootfs.Name(root))
		if err != nil {
			return 0, fmt.Errorf("open directory %q: %w", root, err)
		}
		n, err := planner.CountPending(ctx, files, root, filesource.OptionsFor(cfg.Sources, nil), budget-total)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// imageProgressLine is "Descrevendo imagens: 12/50 (24%) · 3 descritas, … · ETA ~1m40s".
func imageProgressLine(tally imagecaption.Tally, total int, tracker *etaTracker, language Language) string {
	done := tally.Described + tally.Reused + tally.Pending + tally.Unreadable
	prefix := language.pick("Descrevendo imagens: ", "Describing images: ")
	return prefix + progressBar(done, total) + " · " + imageTally(tally, language) + etaSuffix(tracker, total-done)
}

func (env commandEnv) describerLoader(cfg config.Config) imagecaption.DescriberLoader {
	return func() (imagecaption.ClosableDescriber, error) {
		describer, err := env.toolkit.LoadImageDescriber(cfg.Generation, cfg.Vision, env.logger)
		if err != nil {
			return nil, err
		}
		return env.ingestRun.paceDescriber(cfg, describer), nil
	}
}

func imageSettings(cfg config.Config) imagecaption.Settings {
	return imagecaption.Settings{MaxImageBytes: cfg.Ingest.MaxImageBytes, MaxImagesPerRun: cfg.Ingest.MaxImagesPerRun,
		Model: cfg.Generation.ModelName()}
}

// Counted phrases of the image report; the noun, "imagens", is implied.
var (
	describedNoun  = nounForms{"descrita", "descritas", "described", "described"}
	reusedNoun     = nounForms{"reaproveitada", "reaproveitadas", "reused", "reused"}
	pendingNoun    = nounForms{"para depois", "para depois", "left for later", "left for later"}
	unreadableNoun = nounForms{"ilegível", "ilegíveis", "unreadable", "unreadable"}
)

// imageTally is "3 descritas, 1 reaproveitada, 45 para depois, 0 ilegíveis".
func imageTally(tally imagecaption.Tally, language Language) string {
	return language.count(tally.Described, describedNoun) + ", " + language.count(tally.Reused, reusedNoun) + ", " +
		language.count(tally.Pending, pendingNoun) + ", " + language.count(tally.Unreadable, unreadableNoun)
}

// printImageReport prints the tally when there was anything to do, and how
// to go on when images were left for later.
func printImageReport(env commandEnv, tally imagecaption.Tally) {
	if tally == (imagecaption.Tally{}) {
		return
	}
	fmt.Fprintf(env.stdout, "%-8s %s\n", env.language.pick("imagens", "images"), imageTally(tally, env.language))
	if tally.Pending > 0 {
		fmt.Fprintln(env.stdout, env.language.pick("         as imagens para depois são descritas nas próximas execuções de `cade ingest file`",
			"         images left for later are described by the next runs of `cade ingest file`"))
	}
}
