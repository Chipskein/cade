package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/storage"
)

// personNamed is the one full name key a typed name matches; none or
// several stop `--person` before it touches anything, since erasing or
// exporting must name exactly one person (#86).
func (env commandEnv) personNamed(ctx context.Context, store storage.EventStore, name string) (string, error) {
	keys, err := store.PeopleNamed(ctx, name)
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

// eventsOfPersonNamed are the events about the one person name means.
func (env commandEnv) eventsOfPersonNamed(ctx context.Context, store storage.EventStore, name string) ([]event.Event, error) {
	key, err := env.personNamed(ctx, store, name)
	if err != nil {
		return nil, err
	}
	return store.EventsOfPerson(ctx, key)
}

// forgetPerson lists everything about the person and deletes it once
// confirmed; the entities left without events go with them (PRIVACY,
// rule 4).
func (env commandEnv) forgetPerson(ctx context.Context, name string, yes bool) error {
	return env.withStore(ctx, func(_ config.Config, store storage.EventStore) error {
		events, err := env.eventsOfPersonNamed(ctx, store, name)
		if err != nil {
			return err
		}
		return env.reviewAndDelete(ctx, store, events, yes)
	})
}
