package sqlitestore

import (
	"context"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

const someone = "someone-else"

// facesSentTo is what store has for a computer that has nothing.
func facesSentTo(t *testing.T, store *Store, computer string) storage.ChangePage {
	t.Helper()
	page, err := store.Changes(context.Background(), storage.ChangeRequest{Stream: storage.FacesStream, For: computer, Limit: 99})
	testcheck.NoError(t, err)
	gone, err := store.Changes(context.Background(), storage.ChangeRequest{Stream: storage.ForgottenFacesStream, For: computer, Limit: 99})
	testcheck.NoError(t, err)
	page.ForgottenFaces = gone.ForgottenFaces
	return page
}

func receiveFaces(t *testing.T, store *Store, page storage.ChangePage) (changed int) {
	t.Helper()
	ctx := context.Background()
	batch, err := store.BeginSync(ctx)
	testcheck.NoError(t, err)
	for _, gone := range page.ForgottenFaces {
		_, err := batch.ForgetFace(ctx, gone, notebook.ID)
		testcheck.NoError(t, err)
	}
	for _, photo := range page.Faces {
		merged, err := batch.MergeFaces(ctx, photo, notebook.ID)
		testcheck.NoError(t, err)
		if merged {
			changed++
		}
	}
	testcheck.NoError(t, batch.Commit())
	return changed
}

func TestFacesCrossWithTheirNames(t *testing.T) {
	from, to := openTestStore(t), openTestStore(t)
	found := saveScanned(t, from, "/fotos/a.jpg", "h1", faceAt(0), faceOnTheRight(50))
	judge(t, from, found[0].ID, "João Silva", storage.FaceConfirmed)
	mustSave(t, to, imageFileEvent("/fotos/a.jpg", "h1", event.CaptionPending, ""), nil)
	if changed := receiveFaces(t, to, facesSentTo(t, from, someone)); changed != 1 {
		t.Fatalf("expected one photo changed, got %d", changed)
	}
	faces := facesOf(t, to, "h1")
	if len(faces) != 2 || faces[0].Person != "João Silva" || faces[1].Person != "" {
		t.Fatalf("expected both faces and the name, got %+v", faces)
	}
	expectAppearances(t, to, photoUID("/fotos/a.jpg")+": João Silva 1")
	if similar, err := to.SimilarFaces(context.Background(), faces[0].ID, 1); err != nil || similar[0].Similarity < 0.63 || similar[0].Similarity > 0.65 {
		t.Fatalf("expected the vectors intact (cos 50° is 0.64), got %+v (err %v)", similar, err)
	}
	if back := facesSentTo(t, to, notebook.ID); len(back.Faces) != 0 {
		t.Fatalf("expected nothing sent back, got %+v", back.Faces)
	}
	if changed := receiveFaces(t, to, facesSentTo(t, from, someone)); changed != 0 {
		t.Fatalf("expected nothing changed the second time, got %d", changed)
	}
}

func TestFacesOfAPhotoNotHereAreLeftOut(t *testing.T) {
	from, to := openTestStore(t), openTestStore(t)
	saveScanned(t, from, "/fotos/a.jpg", "h1", faceAt(0))
	if changed := receiveFaces(t, to, facesSentTo(t, from, someone)); changed != 0 || countRows(t, to, "faces") != 0 {
		t.Fatalf("expected no face without its photo, got %d", changed)
	}
}

// Both searched the photo; the last name given is the one both end with.
func TestTheLastNameGivenWinsOnBothComputers(t *testing.T) {
	first, second := openTestStore(t), openTestStore(t)
	judge(t, first, saveScanned(t, first, "/fotos/a.jpg", "h1", faceAt(0))[0].ID, "Jose", storage.FaceConfirmed)
	time.Sleep(2 * time.Millisecond)
	judge(t, second, saveScanned(t, second, "/fotos/a.jpg", "h1", faceAt(1))[0].ID, "João Silva", storage.FaceConfirmed)
	receiveFaces(t, second, facesSentTo(t, first, someone))
	receiveFaces(t, first, facesSentTo(t, second, someone))
	for _, store := range []*Store{first, second} {
		if faces := facesOf(t, store, "h1"); len(faces) != 1 || faces[0].Person != "João Silva" {
			t.Fatalf("expected the last name on both, got %+v", faces)
		}
	}
}

func TestVerdictsSaidAtOnceEndAlike(t *testing.T) {
	ana := storage.SyncedVerdict{Person: "Ana", Verdict: storage.FaceConfirmed, JudgedAt: baseTime}
	bia := storage.SyncedVerdict{Person: "Bia", Verdict: storage.FaceConfirmed, JudgedAt: baseTime}
	if prevails(ana, []storage.SyncedVerdict{bia}) == prevails(bia, []storage.SyncedVerdict{ana}) {
		t.Fatal("expected the same person to win from both sides")
	}
	notAna := storage.SyncedVerdict{Person: "ANA", Verdict: storage.FaceRejected, JudgedAt: baseTime}
	if prevails(ana, []storage.SyncedVerdict{notAna}) == prevails(notAna, []storage.SyncedVerdict{ana}) || prevails(ana, []storage.SyncedVerdict{ana}) {
		t.Fatal("expected one of the two to win, and nothing to win over itself")
	}
	if !prevails(notAna, []storage.SyncedVerdict{bia}) {
		t.Fatal("expected a rejection to live with another person's confirmation")
	}
}

func TestAForgottenFaceLeavesTheOtherComputer(t *testing.T) {
	ctx, from, to := context.Background(), openTestStore(t), openTestStore(t)
	found := saveScanned(t, from, "/fotos/a.jpg", "h1", faceAt(0), faceOnTheRight(50))
	judge(t, from, found[0].ID, "João Silva", storage.FaceConfirmed)
	mustSave(t, to, imageFileEvent("/fotos/a.jpg", "h1", event.CaptionPending, ""), nil)
	before := facesSentTo(t, from, someone)
	receiveFaces(t, to, before)
	_, err := from.ForgetFacesOf(ctx, "joao silva")
	testcheck.NoError(t, err)
	receiveFaces(t, to, facesSentTo(t, from, someone))
	if faces := facesOf(t, to, "h1"); len(faces) != 1 || faces[0].Person != "" {
		t.Fatalf("expected only the other face left, got %+v", faces)
	}
	expectAppearances(t, to)
	unsearched := openTestStore(t)
	mustSave(t, unsearched, imageFileEvent("/fotos/a.jpg", "h1", event.CaptionPending, ""), nil)
	receiveFaces(t, unsearched, storage.ChangePage{ForgottenFaces: facesSentTo(t, to, someone).ForgottenFaces})
	receiveFaces(t, unsearched, before)
	if faces := facesOf(t, unsearched, "h1"); len(faces) != 1 || !faces[0].Box.SamePlace(faceOnTheRight(0).Box) {
		t.Fatalf("expected an old package not to bring the face back, got %+v", faces)
	}
	testcheck.NoError(t, unsearched.SaveFaces(ctx, "h2", testFaceModel, []face.Face{faceAt(0)}))
}
