package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/storage"
)

// Subcommands of `cade faces` (#23).
const (
	facesCommand        = "faces"
	facesShowCommand    = "show"
	facesNameCommand    = "name"
	facesSimilarCommand = "similar"
	facesReviewCommand  = "review"
	facesForgetCommand  = "forget"
)

// similarFacesShown fills a screen; the closest come first.
const similarFacesShown = 10

func runFaces(ctx context.Context, env commandEnv, args []string) error {
	if len(args) == 0 {
		return runFacesSummary(ctx, env)
	}
	commands := map[string]subcommand{
		facesShowCommand:    runFacesShow,
		facesNameCommand:    runFacesName,
		facesSimilarCommand: runFacesSimilar,
		facesReviewCommand:  runFacesReview,
		facesForgetCommand:  runFacesForget,
	}
	command, found := commands[args[0]]
	if !found {
		return fmt.Errorf(env.language.pick("use cade faces, ou cade faces show, name, similar, review ou forget, recebido %q",
			"use cade faces, or cade faces show, name, similar, review or forget, got %q"), args[0])
	}
	return command(ctx, env, args[1:])
}

func (env commandEnv) withFaces(ctx context.Context, use func(cfg config.Config, index storage.FaceIndex, store storage.EventStore) error) error {
	return env.withStore(ctx, func(cfg config.Config, store storage.EventStore) error {
		index, err := env.faceIndexOf(store)
		if err != nil {
			return err
		}
		return use(cfg, index, store)
	})
}

// Counted phrases of the summary.
var (
	namedFaceNoun    = nounForms{"com nome", "com nome", "named", "named"}
	personNoun       = nounForms{"pessoa", "pessoas", "person", "people"}
	waitingPhotoNoun = nounForms{"foto ainda não examinada", "fotos ainda não examinadas", "photo not searched yet", "photos not searched yet"}
)

func runFacesSummary(ctx context.Context, env commandEnv) error {
	return env.withFaces(ctx, func(cfg config.Config, index storage.FaceIndex, _ storage.EventStore) error {
		counts, err := index.FaceCounts(ctx)
		if err != nil {
			return err
		}
		waiting, err := index.ImagesWithoutFaceScan(ctx)
		if err != nil {
			return err
		}
		language := env.language
		fmt.Fprintf(env.stdout, "%s: %s, %s (%s)\n", language.count(counts.Images, searchedPhotoNoun), language.count(counts.Faces, faceNoun),
			language.count(counts.Named, namedFaceNoun), language.count(counts.People, personNoun))
		if len(waiting) > 0 {
			fmt.Fprintln(env.stdout, language.count(len(waiting), waitingPhotoNoun)+env.howToSearch(cfg))
		}
		return nil
	})
}

// howToSearch says what makes the waiting photos be searched.
func (env commandEnv) howToSearch(cfg config.Config) string {
	if !cfg.Sources.Faces {
		return env.language.pick("; `sources.faces` está desligado", "; `sources.faces` is off")
	}
	return env.language.pick("; rode `cade ingest file`", "; run `cade ingest file`")
}

func runFacesShow(ctx context.Context, env commandEnv, args []string) error {
	target, err := env.onlyPhoto(args, facesShowCommand)
	if err != nil {
		return err
	}
	return env.withFaces(ctx, func(cfg config.Config, index storage.FaceIndex, _ storage.EventStore) error {
		faces, err := env.facesOfPhoto(ctx, cfg, index, target)
		if err != nil {
			return err
		}
		if len(faces) == 0 {
			fmt.Fprintln(env.stdout, env.language.pick("nenhum rosto nesta foto.", "no face in this photo."))
		}
		for _, stored := range faces {
			fmt.Fprintln(env.stdout, faceLine(stored, env.language))
		}
		return nil
	})
}

func (env commandEnv) onlyPhoto(args []string, command string) (photoTarget, error) {
	if len(args) != 1 {
		return photoTarget{}, fmt.Errorf(env.language.pick("use cade faces %s FOTO, recebido %q", "use cade faces %s PHOTO, got %q"), command, args)
	}
	return env.photoTargetOf(args[0])
}

func runFacesSimilar(ctx context.Context, env commandEnv, args []string) error {
	target, err := env.onlyPhoto(args, facesSimilarCommand)
	if err != nil {
		return err
	}
	return env.withFaces(ctx, func(cfg config.Config, index storage.FaceIndex, _ storage.EventStore) error {
		chosen, err := env.chosenFace(ctx, cfg, index, target)
		if err != nil {
			return err
		}
		similar, err := index.SimilarFaces(ctx, chosen.ID, similarFacesShown)
		if err != nil {
			return err
		}
		for _, other := range similar {
			fmt.Fprintf(env.stdout, "%3.0f%%  %s#%d%s\n", percentOf(other.Similarity), other.Image.Path, other.Number, nameSuffix(other.Person))
		}
		return nil
	})
}

func runFacesName(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(facesCommand+" "+facesNameCommand, env.stderr, env.language)
	samePerson := yesFlag(flags, env.language.pick("se o nome for de uma pessoa já conhecida, é ela, sem perguntar", "when the name is of a person already known, it is them, without asking"))
	positional, err := parseCommandFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) != 2 {
		return errors.New(env.language.pick("use cade faces name NOME FOTO[#N]", "use cade faces name NAME PHOTO[#N]"))
	}
	target, err := env.photoTargetOf(positional[1])
	if err != nil {
		return err
	}
	return env.withFaces(ctx, func(cfg config.Config, index storage.FaceIndex, store storage.EventStore) error {
		chosen, err := env.chosenFace(ctx, cfg, index, target)
		if err != nil {
			return err
		}
		person, err := env.personToName(ctx, store, index, positional[0], *samePerson)
		if err != nil {
			return err
		}
		return env.nameFace(ctx, index, chosen, person)
	})
}

func yesFlag(flags *flag.FlagSet, usage string) *bool { return flags.Bool("yes", false, usage) }

// nameFace confirms the face and reads the name back: a person already known
// keeps the name they had, whatever the spelling typed.
func (env commandEnv) nameFace(ctx context.Context, index storage.FaceIndex, chosen storage.StoredFace, person string) error {
	if err := index.JudgeFace(ctx, chosen.ID, person, storage.FaceConfirmed); err != nil {
		return err
	}
	faces, _, err := index.FacesOfImage(ctx, chosen.Image.SHA256)
	if err != nil {
		return err
	}
	for _, stored := range faces {
		if stored.ID == chosen.ID {
			fmt.Fprintln(env.stdout, faceLine(stored, env.language))
		}
	}
	fmt.Fprintln(env.stdout, env.language.pick("veja rostos parecidos com `cade faces review`", "see faces like it with `cade faces review`"))
	return nil
}
