package sqlitestore

import (
	"context"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
	"github.com/chipskein/cade/internal/testfakes"
)

const testFaceModel = "sface.onnx"

// faceAt is a face whose vector is angle degrees from the first axis, so two
// faces are cos(difference) similar.
func faceAt(degrees float64) face.Face {
	vector := make([]float32, face.VectorSize)
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	vector[0], vector[1] = float32(cos), float32(sin)
	return face.Face{Box: face.Box{X: 0.1, Y: 0.2, Width: 0.3, Height: 0.4}, Confidence: 0.93, Vector: vector}
}

// saveScanned stores a photo at path and the faces found in it.
func saveScanned(t *testing.T, store *Store, path, sha256 string, faces ...face.Face) []storage.StoredFace {
	t.Helper()
	mustSave(t, store, imageFileEvent(path, sha256, event.CaptionPending, ""), nil)
	testcheck.NoError(t, store.SaveFaces(context.Background(), sha256, testFaceModel, faces))
	return facesOf(t, store, sha256)
}

func facesOf(t *testing.T, store storage.FaceIndex, sha256 string) []storage.StoredFace {
	t.Helper()
	faces, searched, err := store.FacesOfImage(context.Background(), sha256)
	if err != nil || !searched {
		t.Fatalf("faces of %q: searched=%v, %v", sha256, searched, err)
	}
	return faces
}

func judge(t *testing.T, store storage.FaceIndex, id int64, name string, verdict storage.FaceVerdict) {
	t.Helper()
	testcheck.NoError(t, store.JudgeFace(context.Background(), id, name, verdict))
}

func countRows(t *testing.T, store *Store, from string) int {
	t.Helper()
	var count int
	testcheck.NoError(t, store.db.QueryRow(`SELECT COUNT(*) FROM `+from).Scan(&count))
	return count
}

func TestImagesWithoutFaceScanListsEachPresentImageOnce(t *testing.T) {
	store := openTestStore(t)
	mustSave(t, store, imageFileEvent("/fotos/b.jpg", "h1", event.CaptionDescribed, ""), nil)
	mustSave(t, store, imageFileEvent("/fotos/a.jpg", "h1", event.CaptionDescribed, ""), nil)
	mustSave(t, store, imageFileEvent("/fotos/c.jpg", "h2", event.CaptionPending, ""), nil)
	removed := imageFileEvent("/fotos/d.jpg", "h3", event.CaptionDescribed, "")
	removed.Metadata[event.RemovedAtKey] = "1"
	mustSave(t, store, removed, nil)
	testcheck.NoError(t, store.SaveFaces(context.Background(), "h2", testFaceModel, nil))
	images, err := store.ImagesWithoutFaceScan(context.Background())
	if err != nil || !slices.Equal(images, []storage.ImageFile{{SHA256: "h1", Path: "/fotos/a.jpg"}}) {
		t.Fatalf("images = %+v, %v; want only h1, once", images, err)
	}
}

func TestSaveFacesKeepsEachFaceAndItsPlace(t *testing.T) {
	store := openTestStore(t)
	faces := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0), faceAt(90))
	if len(faces) != 2 || faces[1].Number != 2 || faces[0].Box != faceAt(0).Box || faces[0].Confidence != 0.93 || faces[0].Image.Path != "/fotos/a.jpg" {
		t.Fatalf("faces = %+v", faces)
	}
	if faces[0].Vector != nil {
		t.Error("the vector left the store")
	}
	testcheck.NoError(t, store.SaveFaces(context.Background(), "gone", testFaceModel, []face.Face{faceAt(0)}))
	if _, searched, err := store.FacesOfImage(context.Background(), "gone"); searched || err != nil {
		t.Errorf("an image that is not stored counts as searched (%v)", err)
	}
}

func TestSimilarFacesComeClosestFirst(t *testing.T) {
	store := openTestStore(t)
	reference := saveScanned(t, store, "/fotos/a.jpg", "h1", faceAt(0))[0]
	saveScanned(t, store, "/fotos/b.jpg", "h2", faceAt(80), faceAt(30))
	similar, err := store.SimilarFaces(context.Background(), reference.ID, 10)
	if err != nil || len(similar) != 2 || similar[0].Number != 2 || math.Abs(similar[0].Similarity-math.Cos(math.Pi/6)) > 1e-3 {
		t.Fatalf("similar = %+v, %v; want the one at 30 degrees first", similar, err)
	}
	if limited, _ := store.SimilarFaces(context.Background(), reference.ID, 1); len(limited) != 1 {
		t.Errorf("limit ignored: %+v", limited)
	}
}

// Both stores must suggest the same: the fake backs the CLI tests.
func TestSuggestionsSkipTheNamedAndTheRejected(t *testing.T) {
	stores := map[string]interface {
		storage.FaceIndex
		storage.EventWriter
	}{"sqlite": openTestStore(t), "fake": testfakes.NewFakeEventStore()}
	for name, store := range stores {
		ctx := context.Background()
		for hash, degrees := range map[string]float64{"known": 0, "near": 10, "wrong": 20, "far": 90} {
			_, err := store.SaveEvent(ctx, imageFileEvent("/fotos/"+hash+".jpg", hash, event.CaptionPending, ""), nil)
			testcheck.NoError(t, err)
			testcheck.NoError(t, store.SaveFaces(ctx, hash, testFaceModel, []face.Face{faceAt(degrees)}))
		}
		judge(t, store, facesOf(t, store, "known")[0].ID, "João Silva", storage.FaceConfirmed)
		if suggested := suggestedHashes(t, store, ""); suggested != "near wrong" {
			t.Errorf("%s: suggested %q, want the near ones, closest first", name, suggested)
		}
		judge(t, store, facesOf(t, store, "wrong")[0].ID, "João Silva", storage.FaceRejected)
		if suggested := suggestedHashes(t, store, "joao silva"); suggested != "near" {
			t.Errorf("%s: suggested %q after a rejection, want only near", name, suggested)
		}
		if suggested := suggestedHashes(t, store, "ana"); suggested != "" {
			t.Errorf("%s: suggested %q for someone else", name, suggested)
		}
		counts, err := store.FaceCounts(ctx)
		if err != nil || counts != (storage.FaceCounts{Images: 4, Faces: 4, Named: 1, People: 1}) {
			t.Errorf("%s: counts = %+v, %v", name, counts, err)
		}
		if people, err := store.PeopleWithFaces(ctx, "joão"); err != nil || !slices.Equal(people, []string{"joao silva"}) {
			t.Errorf("%s: people = %q, %v", name, people, err)
		}
	}
}

func suggestedHashes(t *testing.T, store storage.FaceIndex, personKey string) string {
	t.Helper()
	suggestions, err := store.SuggestFaces(context.Background(), personKey, 0.5)
	testcheck.NoError(t, err)
	var hashes []string
	for _, suggestion := range suggestions {
		if suggestion.PersonName != "João Silva" || suggestion.PersonKey != "joao silva" {
			t.Errorf("suggested person %q (%q)", suggestion.PersonName, suggestion.PersonKey)
		}
		hashes = append(hashes, suggestion.Image.SHA256)
	}
	return strings.Join(hashes, " ")
}

func TestFaceTablesAreAddedToAnOlderDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cade.db")
	store, err := Open(context.Background(), path)
	testcheck.NoError(t, err)
	mustSave(t, store, imageFileEvent("/fotos/a.jpg", "h1", event.CaptionDescribed, ""), nil)
	for _, statement := range []string{`DROP TABLE face_verdicts`, `DROP TABLE faces`, `DROP TABLE face_scans`, `PRAGMA user_version = 14`} {
		_, err := store.db.Exec(statement)
		testcheck.NoError(t, err)
	}
	testcheck.NoError(t, store.Close())
	store, err = Open(context.Background(), path)
	testcheck.NoError(t, err)
	defer store.Close()
	if images, err := store.ImagesWithoutFaceScan(context.Background()); err != nil || len(images) != 1 {
		t.Fatalf("images = %+v, %v; want the stored one still to search", images, err)
	}
}

// appearances lists "event: person" for the links, and the relations.
func appearances(t *testing.T, store *Store) []string {
	t.Helper()
	rows, err := store.db.Query(`SELECT events.uid || ': ' || person.canonical_name || ' ' || (SELECT COUNT(*) FROM relationships
		WHERE relation = ? AND from_entity_id = person.id AND source_event_id = events.id)
		FROM event_entities JOIN events ON events.id = event_id JOIN entities AS person ON person.id = entity_id WHERE role = ? ORDER BY 1`,
		string(entity.RelationAppearsIn), string(entity.RoleAppears))
	testcheck.NoError(t, err)
	found, err := collectStrings(rows)
	testcheck.NoError(t, err)
	return found
}
