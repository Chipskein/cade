package syncsession

import (
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

const photoHash = "h1"

func (s Side) keepPhoto(t *testing.T) {
	t.Helper()
	store := openedStore(s)
	photo := event.Event{UID: "photo", Source: event.SourceFile, Timestamp: noon, Content: "a.jpg", Metadata: event.Metadata{"path": "/fotos/a.jpg", event.ImageSHA256Key: photoHash}}
	_, err := store.SaveEvent(ctx, photo, nil)
	testcheck.NoError(t, err)
	found := face.Face{Box: face.Box{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2}, Confidence: 0.9, Vector: make([]float32, face.VectorSize)}
	found.Vector[0] = 1
	testcheck.NoError(t, store.SaveFaces(ctx, photoHash, "sface", []face.Face{found}))
	faces, _, err := store.FacesOfImage(ctx, photoHash)
	testcheck.NoError(t, err)
	testcheck.NoError(t, store.JudgeFace(ctx, faces[0].ID, "João Silva", storage.FaceConfirmed))
}

func (s Side) namedFaces(t *testing.T) int {
	t.Helper()
	counts, err := openedStore(s).FaceCounts(ctx)
	testcheck.NoError(t, err)
	return counts.Named
}

func syncTwice(t *testing.T, one, other Side) {
	t.Helper()
	for range 2 {
		called, answered := talk(one, other, neverFalls, neverFalls)
		testcheck.NoError(t, called.err)
		testcheck.NoError(t, answered.err)
	}
}

func TestFacesCrossOnlyWhenBothWantThem(t *testing.T) {
	desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
	desktop.Sources, notebook.Sources = []event.Source{event.SourceFile}, []event.Source{event.SourceFile}
	desktop.keepPhoto(t)
	for _, wants := range []struct{ desktop, notebook string }{{"", ""}, {"", "sface"}, {"sface", ""}, {"sface", "another"}} {
		if wants.notebook == "another" {
			notebook = newSide(t, "another")
		}
		desktop.FaceModel, notebook.FaceModel = wants.desktop, wants.notebook
		if syncTwice(t, desktop, notebook); notebook.namedFaces(t) != 0 {
			t.Fatalf("expected no face with %+v", wants)
		}
	}
	notebook = newSide(t, "notebook")
	desktop.FaceModel = "sface"
	syncTwice(t, desktop, notebook)
	notebook.FaceModel = "sface"
	if syncTwice(t, desktop, notebook); notebook.namedFaces(t) != 1 {
		t.Fatal("expected turning it on to bring the faces already passed over")
	}
}

func TestAForgottenFaceLeavesEvenWithFacesOff(t *testing.T) {
	desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
	desktop.Sources = []event.Source{event.SourceFile}
	desktop.FaceModel, notebook.FaceModel = "sface", "sface"
	desktop.keepPhoto(t)
	syncTwice(t, desktop, notebook)
	desktop.FaceModel, notebook.FaceModel = "", ""
	_, err := openedStore(desktop).ForgetFacesOf(ctx, "joao silva")
	testcheck.NoError(t, err)
	if syncTwice(t, desktop, notebook); notebook.namedFaces(t) != 0 {
		t.Fatal("expected the face gone from the other computer too")
	}
}
