package sqlitestore

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testcheck"
)

// FTS5 stores a word without the prefix it shares with the word before it,
// so the tests look for the endings of the forgotten note's words: one from
// its text, one from its path. No other note, and no schema text, has them.
const (
	forgottenTextEnding = "rrocos"
	forgottenPathEnding = "zimbra"
)

var forgottenEndings = []string{forgottenTextEnding, forgottenPathEnding}

func noteAbout(uid, path, text string, offset time.Duration) event.Event {
	return event.Event{UID: uid, Source: event.SourceFile, Timestamp: baseTime.Add(offset), Content: text,
		Metadata: event.File{Path: path}.Metadata()}
}

// storeWithNotes holds the note to forget between two others, each saved in
// its own transaction, hence in its own segment of the indexes.
func storeWithNotes(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cade.db")
	store, err := Open(context.Background(), path)
	testcheck.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	mustSave(t, store, noteAbout("antes", "/notas/lisboa.md", "roteiro de Lisboa", 0), []float32{1, 0})
	mustSave(t, store, noteAbout("viagem", "/notas/cazimbra.md", "viagem ao Marrocos", time.Hour), []float32{0, 1})
	mustSave(t, store, noteAbout("depois", "/notas/porto.md", "roteiro do Porto", 2*time.Hour), []float32{1, 1})
	return store, path
}

// endingsOnDisk are the forgotten endings found in the database or its WAL.
func endingsOnDisk(t *testing.T, path string) []string {
	t.Helper()
	database, err := os.ReadFile(path)
	testcheck.NoError(t, err)
	wal, _ := os.ReadFile(path + "-wal")
	var found []string
	for _, ending := range forgottenEndings {
		if bytes.Contains(database, []byte(ending)) || bytes.Contains(wal, []byte(ending)) {
			found = append(found, ending)
		}
	}
	return found
}

func assertNoneOnDisk(t *testing.T, path string) {
	t.Helper()
	if found := endingsOnDisk(t, path); len(found) != 0 {
		t.Fatalf("expected no forgotten word in %s or its WAL, found %q", path, found)
	}
}

func assertKeywordHits(t *testing.T, store *Store, match string, want int) {
	t.Helper()
	if got := len(lexicalUIDs(t, store, match)); got != want {
		t.Fatalf("%q matched %d events, want %d", match, got, want)
	}
}

func TestStoredWordsAreOnDiskUntilForgotten(t *testing.T) {
	_, path := storeWithNotes(t)
	if found := endingsOnDisk(t, path); len(found) != len(forgottenEndings) {
		t.Fatalf("expected the stored words %q on disk, found %q", forgottenEndings, found)
	}
}

func TestForgettingLeavesNoWordInTheKeywordIndexes(t *testing.T) {
	ctx := context.Background()
	forgets := map[string]struct {
		forget func(*Store) error
		left   int
	}{
		"source": {func(s *Store) error { _, err := s.DeleteSource(ctx, event.SourceFile); return err }, 0},
		"uid":    {func(s *Store) error { _, err := s.DeleteEvent(ctx, "viagem"); return err }, 2},
		"retention": {func(s *Store) error {
			_, err := s.DeleteBefore(ctx, event.SourceFile, baseTime.Add(90*time.Minute))
			return err
		}, 1},
	}
	for name, c := range forgets {
		t.Run(name, func(t *testing.T) {
			store, path := storeWithNotes(t)
			testcheck.NoError(t, c.forget(store))
			assertNoneOnDisk(t, path)
			assertKeywordHits(t, store, "roteiro", c.left)
			testcheck.NoError(t, store.Close())
			assertNoneOnDisk(t, path)
		})
	}
}

// editNote replaces the note's text; its path, like its UID, stays.
func editNote(t *testing.T, store *Store) {
	t.Helper()
	edited := noteAbout("viagem", "/notas/cazimbra.md", "viagem cancelada", time.Hour)
	testcheck.NoError(t, store.UpdateEvent(context.Background(), edited, whole(edited, []float32{0, 1})))
}

func TestCompactVectorsErasesTheWordsOfAnEdit(t *testing.T) {
	store, path := storeWithNotes(t)
	editNote(t, store)
	_, err := store.CompactVectors(context.Background())
	testcheck.NoError(t, err)
	if found := endingsOnDisk(t, path); slices.Contains(found, forgottenTextEnding) {
		t.Fatalf("expected no replaced word on disk, found %q", found)
	}
	assertKeywordHits(t, store, "cancelada", 1)
}

func segmentCount(t *testing.T, store *Store, index string) int {
	t.Helper()
	return rowCount(t, store, `SELECT COUNT(DISTINCT segid) FROM `+index+`_idx`)
}

func TestEraseReplacedWordsErasesTheWordsOfAnEdit(t *testing.T) {
	store, path := storeWithNotes(t)
	editNote(t, store)
	testcheck.NoError(t, store.EraseReplacedWords(context.Background()))
	testcheck.NoError(t, store.Close())
	if found := endingsOnDisk(t, path); slices.Contains(found, forgottenTextEnding) {
		t.Fatalf("expected no replaced word on disk, found %q", found)
	}
}

func TestEraseReplacedWordsLeavesAnIndexWithoutDeletionsAlone(t *testing.T) {
	store, _ := storeWithNotes(t)
	for _, index := range keywordIndexes {
		before := segmentCount(t, store, index)
		testcheck.NoError(t, store.EraseReplacedWords(context.Background()))
		if after := segmentCount(t, store, index); before < 2 || after != before {
			t.Fatalf("expected the %d segments of %s untouched, got %d", before, index, after)
		}
	}
}

// forgetAsBefore deletes the note as forget did until schema version 21: the
// rows go and the file is compacted, but the indexes are never merged.
func forgetAsBefore(t *testing.T, store *Store) {
	t.Helper()
	_, err := store.deleteSourceRows(context.Background(), event.SourceFile)
	testcheck.NoError(t, err)
	for _, statement := range []string{`VACUUM`, `PRAGMA user_version = 20`} {
		_, err := store.db.Exec(statement)
		testcheck.NoError(t, err)
	}
}

func TestMigrationErasesWordsForgottenBefore(t *testing.T) {
	store, path := storeWithNotes(t)
	forgetAsBefore(t, store)
	testcheck.NoError(t, store.Close())
	if len(endingsOnDisk(t, path)) == 0 {
		t.Fatal("expected the old forget to leave words on disk, found none")
	}
	migrated, err := Open(context.Background(), path)
	testcheck.NoError(t, err)
	testcheck.NoError(t, migrated.Close())
	assertNoneOnDisk(t, path)
}
