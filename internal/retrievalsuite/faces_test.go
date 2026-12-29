package retrievalsuite

import (
	"context"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testfakes"
)

func corpusPhoto(sha256 string, appearing ...string) CorpusEvent {
	return CorpusEvent{ID: "photo", Source: event.SourceFile, Appearing: appearing,
		Metadata: event.Metadata{event.PathKey: "/fotos/a.jpg", event.ImageSHA256Key: sha256}}
}

func storeOf(corpusEvent CorpusEvent) *testfakes.FakeEventStore {
	store := testfakes.NewFakeEventStore()
	store.Events = []event.Event{{UID: corpusEvent.ID, Source: corpusEvent.Source, Metadata: corpusEvent.Metadata}}
	return store
}

func TestNamePeopleConfirmsEachPersonOfThePhoto(t *testing.T) {
	photo := corpusPhoto("h1", "Ana", "João")
	store := storeOf(photo)
	if err := namePeople(context.Background(), store, []CorpusEvent{{ID: "note"}, photo}); err != nil {
		t.Fatal(err)
	}
	if err := namePeople(context.Background(), store, []CorpusEvent{photo}); err != nil || len(store.Faces.Scans["h1"]) != 2 {
		t.Errorf("a second run over the same store: %v, faces %+v", err, store.Faces.Scans["h1"])
	}
	graph := storage.GraphFilter{Appearing: []string{"João", "Ana"}}
	if found, err := store.EventsMatching(context.Background(), storage.EventFilter{Graph: graph}); err != nil || len(found) != 1 {
		t.Errorf("events with both = %v, %v", found, err)
	}
}

func TestNamePeopleRefusesAnEventWithoutAnImage(t *testing.T) {
	photo := corpusPhoto("", "Ana")
	photo.Metadata = event.Metadata{}
	err := namePeople(context.Background(), storeOf(photo), []CorpusEvent{photo})
	if err == nil || !strings.Contains(err.Error(), `"photo"`) {
		t.Errorf("err = %v", err)
	}
}
