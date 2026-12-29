package sqlitestore

import (
	"context"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/representation"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

func saveSynced(t *testing.T, store *Store, synced storage.SyncedEvent) {
	t.Helper()
	batch, err := store.BeginSync(context.Background())
	testcheck.NoError(t, err)
	testcheck.NoError(t, batch.SaveSynced(context.Background(), synced, notebook.ID))
	testcheck.NoError(t, batch.Commit())
}

// describedElsewhere is an image of the notebook, as sync delivers it: the
// event without the description, which comes on the side.
func describedElsewhere(text string, revision int) storage.SyncedEvent {
	image := event.Image{SHA256: "ab", Status: event.CaptionDescribed, Description: text, Model: "m", PromptVersion: revision}
	here := fileWith("/fotos/gato.png", image.Metadata())
	return storage.SyncedEvent{Event: elsewhere(here).WithoutImageText(), Change: 4,
		Origin: storage.FileOrigin{Computer: notebook, UID: here.UID, Version: 4},
		Representations: []storage.OwnedRepresentation{{Owner: imageOwner("ab"), Representation: representation.Representation{
			Modality: representation.ModalityText, Kind: representation.KindDescription, Model: "m", Revision: revision, Content: text}}}}
}

func TestSyncedDescriptionOnlyReplacesAnOlderOne(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	local := event.Image{SHA256: "ab", Status: event.CaptionDescribed, Description: "daqui", Model: "m", PromptVersion: 2}
	mustSave(t, store, fileWith("/fotos/copia.png", local.Metadata()), nil)
	for _, c := range []struct {
		revision int
		want     string
	}{{1, "daqui"}, {3, "de lá"}} {
		saveSynced(t, store, describedElsewhere("de lá", c.revision))
		if known, _, err := store.DescribedImage(ctx, "ab"); err != nil || known.Description != c.want {
			t.Fatalf("revision %d: expected %q, got %q (err %v)", c.revision, c.want, known.Description, err)
		}
	}
}

func TestSyncedEventRemembersHowItCame(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	synced := describedElsewhere("um gato", 1)
	saveSynced(t, store, synced)
	batch, err := store.BeginSync(ctx)
	testcheck.NoError(t, err)
	receipt, err := batch.ReceiptOf(ctx, synced.Event.UID)
	missing, _ := batch.ReceiptOf(ctx, "missing")
	testcheck.NoError(t, batch.Rollback())
	want := storage.Receipt{From: notebook.ID, Change: 4, FileVersion: 4}
	if err != nil || receipt != want || missing != (storage.Receipt{}) {
		t.Fatalf("expected %+v and nothing for a missing event, got %+v and %+v (err %v)", want, receipt, missing, err)
	}
}

func TestSyncedEventWithoutVectorsKeepsTheOnesOfItsText(t *testing.T) {
	store := openTestStore(t)
	ev := sampleEvent("a", event.SourceTeams, 0)
	mustSave(t, store, ev, []float32{1, 0})
	ev.Metadata = event.Metadata{"key": "outro"}
	saveSynced(t, store, storage.SyncedEvent{Event: ev, Change: 1})
	if waiting, err := store.CountEventsWithoutEmbedding(context.Background()); err != nil || waiting != 0 {
		t.Fatalf("expected the vector kept, got %d events without one (err %v)", waiting, err)
	}
}

func TestRolledBackSyncRemembersNothing(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	batch, err := store.BeginSync(ctx)
	testcheck.NoError(t, err)
	testcheck.NoError(t, batch.SaveSynced(ctx, storage.SyncedEvent{Event: sampleEvent("a", event.SourceGit, 0)}, notebook.ID))
	testcheck.NoError(t, batch.SetReceived(ctx, notebook.ID, "git", 9))
	testcheck.NoError(t, batch.Rollback())
	received, err := store.Received(ctx, notebook.ID)
	if _, found, _ := store.StoredEvent(ctx, "a"); err != nil || found || len(received) != 0 {
		t.Fatalf("expected neither event nor position, got %v and %v (err %v)", found, received, err)
	}
}
