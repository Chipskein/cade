package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/faceindex"
	"github.com/chipskein/cade/internal/ingestrun"
	"github.com/chipskein/cade/internal/storage"
)

// faceIndexOf is the store as the keeper of faces (#23).
func (env commandEnv) faceIndexOf(store storage.EventStore) (storage.FaceIndex, error) {
	index, supported := store.(storage.FaceIndex)
	if !supported {
		return nil, errors.New(env.language.pick("este banco não guarda rostos", "this database does not keep faces"))
	}
	return index, nil
}

// findFaces is the last stage of `ingest` with faces on (#23): only after the
// files are stored do their images exist to hold faces. It covers every image
// not searched yet, also those of earlier runs.
func (env commandEnv) findFaces(ctx context.Context, cfg config.Config, store storage.EventStore, plan ingestPlan) error {
	if !cfg.Sources.Faces || len(env.imageRoots(plan.jobs)) == 0 {
		return nil
	}
	index, err := env.faceIndexOf(store)
	if err != nil {
		return err
	}
	status := statusLine{out: env.stderr, interactive: env.toolkit.StderrIsTerminal}
	defer status.clear()
	settings := faceindex.Settings{Model: cfg.Faces.ModelName(), MaxBytes: cfg.Ingest.MaxImageBytes, MaxPerRun: cfg.Ingest.MaxFaceImagesPerRun}
	scanner := faceindex.NewScanner(index, env.toolkit.RootFS, env.faceFinderLoader(ctx, cfg), settings, env.logger)
	tally, err := scanner.Scan(ctx, env.faceProgress(&status))
	status.clear()
	printFaceReport(env, tally)
	return err
}

func (env commandEnv) faceFinderLoader(ctx context.Context, cfg config.Config) func() (faceindex.Finder, error) {
	return func() (faceindex.Finder, error) {
		finder, err := env.toolkit.LoadFaceFinder(cfg.Faces)
		if err != nil {
			return nil, err
		}
		return env.ingestRun.paceFaceFinder(ctx, cfg, finder), nil
	}
}

func (env commandEnv) faceProgress(status *statusLine) func(tally faceindex.Tally, total int) {
	tracker := newETATracker(env.toolkit.Now, etaWindow)
	return func(tally faceindex.Tally, total int) {
		tracker.advance()
		line := env.language.pick("Procurando rostos: ", "Finding faces: ") + progressBar(tally.Done(), total) + etaSuffix(tracker, total-tally.Done())
		status.show(line)
		env.ingestRun.update(ingestrun.StageFindingFaces, func() string { return line })
	}
}

// Counted phrases of the face report.
var (
	searchedPhotoNoun = nounForms{"foto examinada", "fotos examinadas", "photo searched", "photos searched"}
	faceNoun          = nounForms{"rosto", "rostos", "face", "faces"}
)

// printFaceReport says what was found and, since nobody is named
// automatically, how to name them.
func printFaceReport(env commandEnv, tally faceindex.Tally) {
	if tally.Searched+tally.Unreadable == 0 {
		return
	}
	language := env.language
	fmt.Fprintf(env.stdout, "%-8s %s, %s, %s, %s\n", language.pick("rostos", "faces"), language.count(tally.Searched, searchedPhotoNoun),
		language.count(tally.Faces, faceNoun), language.count(tally.Pending, pendingNoun), language.count(tally.Unreadable, unreadableNoun))
	if tally.Pending > 0 {
		fmt.Fprintln(env.stdout, language.pick("         as fotos para depois são examinadas nas próximas execuções de `cade ingest file`",
			"         photos left for later are searched by the next runs of `cade ingest file`"))
	}
	if tally.Faces > 0 {
		fmt.Fprintln(env.stdout, language.pick("         diga de quem são com `cade faces name NOME FOTO` e `cade faces review`",
			"         say who they are with `cade faces name NAME PHOTO` and `cade faces review`"))
	}
}
