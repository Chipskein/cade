package cli

import (
	"context"
	"fmt"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

// uidsPerPage bounds how many events are held while a source is listed.
const uidsPerPage = 500

// forgetSourceEverywhere forgets each event of source, so the other computers
// erase them too, and no ingestion brings them back: `cade forget git --everywhere`.
func (env commandEnv) forgetSourceEverywhere(ctx context.Context, store storage.EventStore, source event.Source, yes bool) error {
	uids, err := uidsOfSource(ctx, store, source)
	if err != nil {
		return err
	}
	if len(uids) == 0 {
		fmt.Fprintf(env.stdout, "%s: %s.\n", source, env.language.count(0, removedEventNoun))
		return nil
	}
	question := env.language.pick("Apagar %s de %s aqui e, nas próximas sincronizações, nos seus outros computadores? Eles não voltam nem com `cade ingest %s`. [s/N] ",
		"Delete %s of %s here and, on the next syncs, on your other computers? Not even `cade ingest %s` brings them back. [y/N] ")
	confirmed, err := env.confirm(yes, fmt.Sprintf(question, env.language.count(len(uids), eventNoun), source, source))
	if err != nil || !confirmed {
		return err
	}
	status := statusLine{out: env.stderr, interactive: env.toolkit.StderrIsTerminal}
	defer status.clear()
	removed, err := store.ForgetEvents(ctx, uids, env.deletionProgress(status, len(uids)))
	if err != nil {
		return err
	}
	status.clear()
	fmt.Fprintf(env.stdout, "%s: %s.\n", source, env.language.count(removed, removedEventNoun))
	return env.noteForgetReach(ctx, store)
}

func uidsOfSource(ctx context.Context, store storage.EventStore, source event.Source) ([]string, error) {
	pager, supported := store.(storage.EventPager)
	if !supported {
		return nil, fmt.Errorf("list the events of %q: the database %T has no pages", source, store)
	}
	var uids []string
	var after storage.EventCursor
	for {
		page, err := pager.EventsAfter(ctx, storage.EventFilter{Source: source}, after, uidsPerPage)
		if err != nil {
			return nil, err
		}
		for _, ev := range page.Events {
			uids = append(uids, ev.UID)
		}
		if page.Done {
			return uids, nil
		}
		after = page.Next
	}
}

// hasSynced reports whether other computers hold what this one does.
func hasSynced(ctx context.Context, store storage.EventStore) (bool, error) {
	index, supported := store.(storage.ComputerIndex)
	if !supported {
		return false, nil
	}
	computers, err := index.Computers(ctx)
	return len(computers) > 0, err
}

// noteForgetReach tells that the other computers still have what was just
// forgotten here, until they sync.
func (env commandEnv) noteForgetReach(ctx context.Context, store storage.EventStore) error {
	synced, err := hasSynced(ctx, store)
	if err == nil && synced {
		fmt.Fprintln(env.stderr, env.language.pick("Seus outros computadores apagam o mesmo quando sincronizarem.", "Your other computers delete the same when they sync."))
	}
	return err
}

// noteOnlyHere warns that deleting a source to ingest it again does not reach
// the other computers, which bring theirs back.
func (env commandEnv) noteOnlyHere(ctx context.Context, store storage.EventStore, source string) error {
	synced, err := hasSynced(ctx, store)
	if err == nil && synced {
		fmt.Fprintf(env.stderr, env.language.pick("Apagado só neste computador: os outros guardam os eventos de %s, e a próxima sincronização os traz de volta. Para apagar em todos: cade forget %s --everywhere\n",
			"Deleted on this computer only: the others keep the events of %s, and the next sync brings them back. To delete everywhere: cade forget %s --everywhere\n"), source, source)
	}
	return err
}

// noteFacesOnlyHere tells that, unlike a person's face, the whole of them is
// deleted on this computer only.
func (env commandEnv) noteFacesOnlyHere(ctx context.Context, store storage.EventStore) error {
	synced, err := hasSynced(ctx, store)
	if err == nil && synced {
		fmt.Fprintln(env.stderr, env.language.pick("Apagados só neste computador; rode `cade faces forget` nos outros também.", "Deleted on this computer only; run `cade faces forget` on the others too."))
	}
	return err
}
