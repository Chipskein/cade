package sqlitestore

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testcheck"
)

func countOf(t *testing.T, store *Store, query string, args ...any) int {
	t.Helper()
	var count int
	testcheck.NoError(t, store.db.QueryRow(query, args...).Scan(&count))
	return count
}

func TestForgetEventsErasesManyAndReportsEach(t *testing.T) {
	store := openTestStore(t)
	var uids []string
	for i := range eventsPerForget + 3 {
		uid := fmt.Sprintf("e%d", i)
		mustSave(t, store, sampleEvent(uid, event.SourceGit, 0), nil)
		uids = append(uids, uid)
	}
	var steps []int
	removed, err := store.ForgetEvents(context.Background(), append(uids, "missing"), func(done int) { steps = append(steps, done) })
	if err != nil || removed != len(uids) || len(steps) != len(uids)+1 || !slices.IsSorted(steps) {
		t.Fatalf("expected %d removed and a step per UID, got %d and %d steps (err %v)", len(uids), removed, len(steps), err)
	}
	if left, waiting := countOf(t, store, `SELECT COUNT(*) FROM events`), countOf(t, store, `SELECT COUNT(*) FROM forget_changes`); left != 0 || waiting != len(uids) {
		t.Fatalf("expected no events and every deletion numbered, got %d and %d", left, waiting)
	}
}

// An interrupted forget keeps what it erased, and none of its text.
func TestInterruptedForgetKeepsTheBatchesDone(t *testing.T) {
	store := openTestStore(t)
	var uids []string
	for i := range eventsPerForget + 1 {
		uid := fmt.Sprintf("e%d", i)
		mustSave(t, store, sampleEvent(uid, event.SourceGit, 0), nil)
		uids = append(uids, uid)
	}
	ctx, cancel := context.WithCancel(context.Background())
	removed, err := store.ForgetEvents(ctx, uids, func(int) { cancel() })
	if err == nil || removed != eventsPerForget || countOf(t, store, `SELECT COUNT(*) FROM events`) != 1 {
		t.Fatalf("expected the first batch gone and an error, got %d (err %v)", removed, err)
	}
}

func TestRetentionStaysOnThisComputer(t *testing.T) {
	store := openTestStore(t)
	mustSave(t, store, sampleEvent("velho", event.SourceGit, 0), nil)
	removed, err := store.DeleteBefore(context.Background(), event.SourceGit, baseTime.AddDate(1, 0, 0))
	forgotten, _ := store.IsForgotten(context.Background(), "velho")
	if err != nil || removed != 1 || !forgotten || countOf(t, store, `SELECT COUNT(*) FROM forget_changes`) != 0 {
		t.Fatalf("expected the event forgotten only here, got removed=%d forgotten=%v (err %v)", removed, forgotten, err)
	}
}

func TestForgettingAFileElsewhereNamesItAsItsComputerDoes(t *testing.T) {
	store := openTestStore(t)
	here := fileVersionEvent("/notas/a.md", "a", fileDay)
	there := elsewhere(here)
	mustSave(t, store, there, nil)
	_, err := store.db.Exec(`INSERT INTO files_elsewhere (event_id, computer, origin_uid, version) SELECT id, ?, ?, 1 FROM events`, notebook.ID, here.UID)
	testcheck.NoError(t, err)
	_, err = store.DeleteEvent(context.Background(), there.UID)
	testcheck.NoError(t, err)
	if countOf(t, store, `SELECT COUNT(*) FROM forget_changes WHERE uid = ? AND computer = ? AND origin_uid = ?`, there.UID, notebook.ID, here.UID) != 1 {
		t.Fatal("expected the deletion to carry the computer and its UID there")
	}
}

func TestDeletingASourceUndoesForgetsOnlyBeforeTheFirstSync(t *testing.T) {
	for name, synced := range map[string]bool{"never synced": false, "synced": true} {
		t.Run(name, func(t *testing.T) {
			store := openTestStore(t)
			ctx := context.Background()
			if synced {
				_, err := store.db.Exec(`INSERT INTO sync_computers (id, name) VALUES ('9f2c', 'notebook')`)
				testcheck.NoError(t, err)
				_, err = store.db.Exec(`INSERT INTO sync_cursors (computer, stream, direction, seq) VALUES ('9f2c', 'git', 'received', 40), ('9f2c', 'teams', 'received', 50)`)
				testcheck.NoError(t, err)
			}
			mustSave(t, store, sampleEvent("a", event.SourceGit, 0), nil)
			_, err := store.DeleteEvent(ctx, "a")
			testcheck.NoError(t, err)
			_, err = store.DeleteSource(ctx, event.SourceGit)
			testcheck.NoError(t, err)
			if forgotten, _ := store.IsForgotten(ctx, "a"); forgotten != synced {
				t.Fatalf("expected forgotten=%v after deleting the source, got %v", synced, forgotten)
			}
			if again := countOf(t, store, `SELECT COUNT(*) FROM sync_cursors WHERE seq = -1 AND stream = 'git'`); again != boolToInt(synced) {
				t.Fatalf("expected the source asked for again only when synced, got %d", again)
			}
		})
	}
}
