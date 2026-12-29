package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/storage"
)

// personNamed is the one full name key a typed name matches; none or
// several stop `--person` before it touches anything, since erasing or
// exporting must name exactly one person (#86).
func (env commandEnv) personNamed(ctx context.Context, store storage.EventStore, name string) (string, error) {
	index, err := env.faceIndexOf(store)
	if err != nil {
		return "", err
	}
	keys, err := knownPeople(ctx, store, index, name)
	if err != nil {
		return "", err
	}
	if len(keys) == 0 {
		return "", errors.New(env.language.pick(fmt.Sprintf("ninguém chamado %q", name), fmt.Sprintf("no one named %q", name)))
	}
	return env.oneOf(name, keys)
}

// oneOf is the only key, or the one typed in full: "Ana" is no one's full name
// when there are an Ana Prado and an Ana Souza.
func (env commandEnv) oneOf(name string, keys []string) (string, error) {
	if typed := listing.NameKey(name); slices.Contains(keys, typed) {
		return typed, nil
	}
	if len(keys) > 1 {
		return "", env.severalPeople(name, keys)
	}
	return keys[0], nil
}

// personRecord is what cade keeps about one person: the events about them and
// the ones showing a photo where the user said they appear (#23).
type personRecord struct {
	key    string
	events []event.Event
	photos []event.Event
}

// all are the events of both kinds, each once.
func (r personRecord) all() []event.Event {
	all := slices.Clone(r.events)
	for _, photo := range r.photos {
		if !slices.ContainsFunc(r.events, func(ev event.Event) bool { return ev.UID == photo.UID }) {
			all = append(all, photo)
		}
	}
	return all
}

func (env commandEnv) recordOfPerson(ctx context.Context, store storage.EventStore, name string) (personRecord, error) {
	key, err := env.personNamed(ctx, store, name)
	if err != nil {
		return personRecord{}, err
	}
	record := personRecord{key: key}
	if record.events, err = store.EventsOfPerson(ctx, key); err != nil {
		return personRecord{}, err
	}
	index, err := env.faceIndexOf(store)
	if err != nil {
		return personRecord{}, err
	}
	record.photos, err = index.EventsShowingPerson(ctx, key)
	return record, err
}

// forgetPerson lists everything about the person and deletes it once
// confirmed; the entities left without events go with them (PRIVACY, rule 4).
// Of a photo only their face goes, before the events, so an interruption never
// leaves the biometric data behind.
func (env commandEnv) forgetPerson(ctx context.Context, name string, yes bool) error {
	return env.withStore(ctx, func(_ config.Config, store storage.EventStore) error {
		record, err := env.recordOfPerson(ctx, store, name)
		if err != nil {
			return err
		}
		if len(record.photos) == 0 {
			return env.reviewAndDelete(ctx, store, record.events, yes)
		}
		index, err := env.faceIndexOf(store)
		if err != nil {
			return err
		}
		if err := env.listPerson(ctx, index, record); err != nil {
			return err
		}
		question := env.language.pick("Apagar estes eventos e os rostos dessa pessoa? As fotos ficam. [s/N] ", "Delete these events and this person's faces? The photos stay. [y/N] ")
		if confirmed, err := env.confirm(yes, question); err != nil || !confirmed {
			return err
		}
		return env.deletePerson(ctx, store, index, record)
	})
}

// listPerson lists what would go, and warns of the faces that would stay: one
// without a name is not known to be the person's.
func (env commandEnv) listPerson(ctx context.Context, index storage.FaceIndex, record personRecord) error {
	env.listEvents(record.events)
	for _, photo := range record.photos {
		fmt.Fprintf(env.stdout, env.language.pick("rosto em %s\n", "face in %s\n"), photo.Headline())
	}
	suggestions, err := index.SuggestFaces(ctx, record.key, face.SamePersonSimilarity)
	if err != nil || len(suggestions) == 0 {
		return err
	}
	fmt.Fprintf(env.stdout, env.language.pick("atenção: %s sem nome e não será apagado; rode antes `cade faces review %q`\n", "careful: %s without a name and will not be deleted; run `cade faces review %q` first\n"),
		env.language.count(len(suggestions), likelyFaceNoun), record.key)
	return nil
}

var likelyFaceNoun = nounForms{"rosto parecido está", "rostos parecidos estão", "similar face is", "similar faces are"}

func (env commandEnv) deletePerson(ctx context.Context, store storage.EventStore, index storage.FaceIndex, record personRecord) error {
	removed, err := index.ForgetFacesOf(ctx, record.key)
	if err != nil {
		return err
	}
	fmt.Fprintln(env.stdout, env.language.count(removed, removedFaceNoun)+".")
	if len(record.events) == 0 {
		return nil
	}
	return env.deleteMatches(ctx, store, record.events)
}
