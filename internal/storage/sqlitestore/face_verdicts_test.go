package sqlitestore

import (
	"context"
	"slices"
	"testing"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

func photoUID(path string) string { return event.StableID(event.SourceFile, path) }

func expectAppearances(t *testing.T, store *Store, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := appearances(t, store); !slices.Equal(got, want) {
		t.Fatalf("appearances = %q, want %q (each with one relation)", got, want)
	}
}

func TestAConfirmedPersonAppearsInEveryCopyOfTheImage(t *testing.T) {
	store := openTestStore(t)
	found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0))[0]
	judge(t, store, found.ID, "João Silva", storage.FaceConfirmed)
	first := photoUID("/fotos/a.jpg") + ": João Silva 1"
	expectAppearances(t, store, first)
	mustSave(t, store, imageFileEvent("/backup/a.jpg", "h1", event.CaptionPending, ""), nil)
	expectAppearances(t, store, first, photoUID("/backup/a.jpg")+": João Silva 1")
	if named := facesOf(t, store, "h1")[0].Person; named != "João Silva" {
		t.Errorf("person = %q", named)
	}
}

// Describing an image replaces its event's links; the confirmation is the
// user's and must stay.
func TestDescribingTheImageKeepsThePersonConfirmed(t *testing.T) {
	store := openTestStore(t)
	found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0))[0]
	judge(t, store, found.ID, "João Silva", storage.FaceConfirmed)
	described := imageFileEvent("/fotos/a.jpg", "h1", event.CaptionDescribed, "um crachá")
	testcheck.NoError(t, store.UpdateEvent(context.Background(), described, nil))
	expectAppearances(t, store, described.UID+": João Silva 1")
}

func TestReplacingThePhotoForgetsItsFaces(t *testing.T) {
	store := openTestStore(t)
	found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0))[0]
	judge(t, store, found.ID, "João Silva", storage.FaceConfirmed)
	testcheck.NoError(t, store.UpdateEvent(context.Background(), imageFileEvent("/fotos/a.jpg", "h2", event.CaptionPending, ""), nil))
	expectAppearances(t, store)
	expectNoFaces(t, store)
}

func TestTheLastPersonSaidReplacesTheOther(t *testing.T) {
	store := openTestStore(t)
	found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0))[0]
	judge(t, store, found.ID, "Jose", storage.FaceConfirmed)
	judge(t, store, found.ID, "João Silva", storage.FaceConfirmed)
	expectAppearances(t, store, photoUID("/fotos/a.jpg")+": João Silva 1")
	if people := countRows(t, store, `entities WHERE type = '`+string(entity.TypePerson)+`'`); people != 1 {
		t.Errorf("%d people left, want only the right one", people)
	}
	if err := store.JudgeFace(context.Background(), 999, "Ana", storage.FaceConfirmed); err == nil {
		t.Error("expected an unknown face refused")
	}
}

func expectNoFaces(t *testing.T, store *Store) {
	t.Helper()
	for _, table := range []string{"faces", "face_verdicts", "face_scans", `entities WHERE type = 'person'`} {
		if left := countRows(t, store, table); left != 0 {
			t.Errorf("%d rows left in %s", left, table)
		}
	}
}

// PRIVACY, rule 4: every forget takes the faces of what it deletes, and a
// person known only by them.
func TestEveryForgetTakesTheFaces(t *testing.T) {
	ctx := context.Background()
	forgetters := map[string]func(*Store) error{
		"event":  func(store *Store) error { _, err := store.DeleteEvent(ctx, photoUID("/fotos/a.jpg")); return err },
		"source": func(store *Store) error { _, err := store.DeleteSource(ctx, event.SourceFile); return err },
		"retention": func(store *Store) error {
			_, err := store.DeleteBefore(ctx, event.SourceFile, baseTime.AddDate(99, 0, 0))
			return err
		},
		"faces": func(store *Store) error { _, err := store.ForgetAllFaces(ctx); return err },
	}
	for name, forget := range forgetters {
		t.Run(name, func(t *testing.T) {
			store := openTestStore(t)
			found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0), faceAt(50))
			judge(t, store, found[0].ID, "João Silva", storage.FaceConfirmed)
			testcheck.NoError(t, forget(store))
			expectNoFaces(t, store)
			expectAppearances(t, store)
		})
	}
}

func TestForgetFacesOfAPersonLeavesThePhotoAndTheOthers(t *testing.T) {
	ctx, store := context.Background(), openTestStore(t)
	found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0), faceAt(50))
	judge(t, store, found[0].ID, "João Silva", storage.FaceConfirmed)
	judge(t, store, found[1].ID, "Ana", storage.FaceConfirmed)
	removed, err := store.ForgetFacesOf(ctx, "joao silva")
	if err != nil || removed != 1 {
		t.Fatalf("removed %d, %v; want one face", removed, err)
	}
	expectAppearances(t, store, photoUID("/fotos/a.jpg")+": Ana 1")
	if _, stored, _ := store.StoredEvent(ctx, photoUID("/fotos/a.jpg")); !stored {
		t.Error("the photo was forgotten too")
	}
	if images, err := store.ImagesWithoutFaceScan(ctx); err != nil || len(images) != 0 {
		t.Errorf("images to search = %+v, %v; the face would come back", images, err)
	}
}

func TestEventsShowingAPersonAreOnlyTheConfirmed(t *testing.T) {
	ctx, store := context.Background(), openTestStore(t)
	found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0), faceAt(50))
	saveScanned(t, store, "/fotos/b.jpg", "h2", faceAt(1))
	judge(t, store, found[0].ID, "João Silva", storage.FaceConfirmed)
	judge(t, store, found[1].ID, "João Silva", storage.FaceRejected)
	events, err := store.EventsShowingPerson(ctx, "joao silva")
	if err != nil || len(events) != 1 || events[0].UID != photoUID("/fotos/a.jpg") {
		t.Fatalf("events = %+v, %v", events, err)
	}
	if events, err := store.EventsShowingPerson(ctx, "ana"); err != nil || len(events) != 0 {
		t.Errorf("events of nobody = %+v, %v", events, err)
	}
}
