package sqlitestore

import (
	"context"
	"database/sql"
	"testing"

	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

// faceOnTheRight does not share a place with faceAt's.
func faceOnTheRight(degrees float64) face.Face {
	found := faceAt(degrees)
	found.Box.X = 0.6
	return found
}

func TestAForgottenFaceStaysAwayFromANewSearch(t *testing.T) {
	ctx, store := context.Background(), openTestStore(t)
	found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0), faceOnTheRight(50))
	judge(t, store, found[0].ID, "João Silva", storage.FaceConfirmed)
	_, err := store.ForgetFacesOf(ctx, "joao silva")
	testcheck.NoError(t, err)
	_, err = store.ForgetAllFaces(ctx)
	testcheck.NoError(t, err)
	testcheck.NoError(t, store.SaveFaces(ctx, "h1", testFaceModel, []face.Face{faceAt(0), faceOnTheRight(50)}))
	if faces := facesOf(t, store, "h1"); len(faces) != 1 || faces[0].Number != 2 {
		t.Fatalf("expected only the other face, with its number, got %+v", faces)
	}
}

func TestDatabasesFromBeforeFaceSyncNumberTheirPhotos(t *testing.T) {
	store := openTestStore(t)
	found := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0))
	judge(t, store, found[0].ID, "João Silva", storage.FaceConfirmed)
	testcheck.NoError(t, store.inTransaction(context.Background(), func(tx *sql.Tx) error {
		return executeAll(context.Background(), tx, []string{`DROP TRIGGER image_searched`, `DROP TRIGGER face_judged`, `DROP TRIGGER face_judged_again`,
			`DROP TABLE face_changes`, `DROP TABLE forgotten_faces`, `ALTER TABLE face_verdicts DROP COLUMN judged_at`})
	}))
	testcheck.NoError(t, store.inTransaction(context.Background(), func(tx *sql.Tx) error { return createFaceSync(context.Background(), tx) }))
	if numbered := countRows(t, store, "face_changes"); numbered != 1 || facesOf(t, store, "h1")[0].Person != "João Silva" {
		t.Fatalf("expected the photo numbered and its face still named, got %d", numbered)
	}
}
