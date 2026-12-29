package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
)

// reviewAnswer is what the user says of a suggestion.
type reviewAnswer int

const (
	reviewStop reviewAnswer = iota
	reviewYes
	reviewNo
	reviewSkip
)

// reviewWords are the answers in both languages; an empty line, or the end of
// the input, stops the review.
var reviewWords = map[string]reviewAnswer{
	"":  reviewStop,
	"s": reviewYes, "sim": reviewYes, "y": reviewYes, "yes": reviewYes,
	"n": reviewNo, "não": reviewNo, "nao": reviewNo, "no": reviewNo,
	"p": reviewSkip, "pular": reviewSkip, "k": reviewSkip, "skip": reviewSkip,
}

// suggestionKey identifies a face and a person across two looks at the index.
type suggestionKey struct {
	faceID    int64
	personKey string
}

func keyOfSuggestion(suggestion storage.FaceSuggestion) suggestionKey {
	return suggestionKey{faceID: suggestion.ID, personKey: suggestion.PersonKey}
}

// reviewTally counts the answers.
type reviewTally struct{ confirmed, rejected int }

// faceReview asks about one suggestion at a time. Each answer changes the
// next ones: a face just confirmed brings those like it, and one just named is
// not asked about again.
type faceReview struct {
	env       commandEnv
	index     storage.FaceIndex
	prompt    *initPrompt
	personKey string
	skipped   map[suggestionKey]bool
	tally     reviewTally
}

func runFacesReview(ctx context.Context, env commandEnv, args []string) error {
	if len(args) > 1 {
		return fmt.Errorf(env.language.pick("use cade faces review [NOME], recebido %q", "use cade faces review [NAME], got %q"), args)
	}
	return env.withFaces(ctx, func(_ config.Config, index storage.FaceIndex, _ storage.EventStore) error {
		personKey, err := env.reviewedPerson(ctx, index, args)
		if err != nil {
			return err
		}
		review := &faceReview{env: env, index: index, prompt: newInitPrompt(env.toolkit.Stdin, env.stdout, env.language), personKey: personKey, skipped: map[suggestionKey]bool{}}
		if err := review.run(ctx); err != nil {
			return err
		}
		review.report()
		return nil
	})
}

// reviewedPerson is the key of the person named in args, "" for everyone.
// Only people with a face have something to compare with.
func (env commandEnv) reviewedPerson(ctx context.Context, index storage.FaceIndex, args []string) (string, error) {
	if len(args) == 0 {
		counts, err := index.FaceCounts(ctx)
		if err == nil && counts.Named == 0 {
			err = errors.New(env.language.pick("nenhum rosto tem nome ainda; comece com `cade faces name NOME FOTO`", "no face has a name yet; start with `cade faces name NAME PHOTO`"))
		}
		return "", err
	}
	keys, err := index.PeopleWithFaces(ctx, args[0])
	if err != nil {
		return "", err
	}
	if len(keys) == 0 {
		return "", fmt.Errorf(env.language.pick("nenhum rosto com o nome %q; comece com `cade faces name`", "no face named %q; start with `cade faces name`"), args[0])
	}
	return env.oneOf(args[0], keys)
}

func (r *faceReview) run(ctx context.Context) error {
	for {
		suggestion, found, err := r.next(ctx)
		if err != nil || !found {
			return err
		}
		answer := r.ask(suggestion)
		if answer == reviewStop {
			return nil
		}
		if err := r.settle(ctx, suggestion, answer); err != nil {
			return err
		}
	}
}

// next is the closest suggestion not skipped in this review.
func (r *faceReview) next(ctx context.Context) (storage.FaceSuggestion, bool, error) {
	suggestions, err := r.index.SuggestFaces(ctx, r.personKey, face.SamePersonSimilarity)
	if err != nil {
		return storage.FaceSuggestion{}, false, err
	}
	for _, suggestion := range suggestions {
		if !r.skipped[keyOfSuggestion(suggestion)] {
			return suggestion, true, nil
		}
	}
	return storage.FaceSuggestion{}, false, nil
}

func (r *faceReview) ask(suggestion storage.FaceSuggestion) reviewAnswer {
	language := r.env.language
	if r.env.toolkit.StdoutIsTerminal && r.env.toolkit.RenderImagePreview != nil {
		fmt.Fprint(r.env.stdout, r.env.toolkit.RenderImagePreview(suggestion.Image.Path))
	}
	fmt.Fprintf(r.env.stdout, "\n%s#%d  %s\n", suggestion.Image.Path, suggestion.Number, facePlace(suggestion.StoredFace, language))
	question := fmt.Sprintf(language.pick("É %s? (%.0f%% parecido) [s]im, [n]ão, [p]ular, Enter termina: ", "Is it %s? (%.0f%% alike) [y]es, [n]o, s[k]ip, Enter stops: "),
		suggestion.PersonName, percentOf(suggestion.Similarity))
	for {
		if answer, understood := reviewWords[strings.ToLower(r.prompt.line(question))]; understood {
			return answer
		}
		fmt.Fprintln(r.env.stdout, language.pick("Resposta não entendida.", "Answer not understood."))
	}
}

func (r *faceReview) settle(ctx context.Context, suggestion storage.FaceSuggestion, answer reviewAnswer) error {
	switch answer {
	case reviewYes:
		r.tally.confirmed++
		return r.index.JudgeFace(ctx, suggestion.ID, suggestion.PersonName, storage.FaceConfirmed)
	case reviewNo:
		r.tally.rejected++
		return r.index.JudgeFace(ctx, suggestion.ID, suggestion.PersonName, storage.FaceRejected)
	}
	r.skipped[keyOfSuggestion(suggestion)] = true
	return nil
}

// Counted phrases of the review.
var (
	confirmedFaceNoun = nounForms{"confirmado", "confirmados", "confirmed", "confirmed"}
	rejectedFaceNoun  = nounForms{"rejeitado", "rejeitados", "rejected", "rejected"}
	skippedFaceNoun   = nounForms{"pulado", "pulados", "skipped", "skipped"}
)

func (r *faceReview) report() {
	language := r.env.language
	if r.tally == (reviewTally{}) && len(r.skipped) == 0 {
		fmt.Fprintln(r.env.stdout, language.pick("nenhuma sugestão respondida.", "no suggestion answered."))
		return
	}
	fmt.Fprintf(r.env.stdout, "%s, %s, %s\n", language.count(r.tally.confirmed, confirmedFaceNoun),
		language.count(r.tally.rejected, rejectedFaceNoun), language.count(len(r.skipped), skippedFaceNoun))
}

// runFacesForget deletes every face and name given to one, and the marks of
// the photos searched, so turning the feature on again starts over.
func runFacesForget(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(facesCommand+" "+facesForgetCommand, env.stderr, env.language)
	yes := yesFlag(flags, env.language.pick("confirma sem perguntar", "confirms without asking"))
	if _, err := parseCommandFlags(flags, args); err != nil {
		return err
	}
	return env.withFaces(ctx, func(cfg config.Config, index storage.FaceIndex, store storage.EventStore) error {
		confirmed, err := env.confirm(*yes, env.language.pick("Apagar todos os rostos e os nomes dados a eles? As fotos ficam. [s/N] ",
			"Delete every face and the names given to them? The photos stay. [y/N] "))
		if err != nil || !confirmed {
			return err
		}
		removed, err := index.ForgetAllFaces(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintln(env.stdout, env.language.count(removed, removedFaceNoun)+".")
		if cfg.Sources.Faces {
			fmt.Fprintln(env.stdout, env.language.pick("`sources.faces` continua ligado: o próximo `cade ingest file` procura de novo.", "`sources.faces` is still on: the next `cade ingest file` searches again."))
		}
		if err := env.noteFacesOnlyHere(ctx, store); err != nil {
			return err
		}
		return env.warnAboutCopies()
	})
}

var removedFaceNoun = nounForms{"rosto apagado", "rostos apagados", "face deleted", "faces deleted"}
