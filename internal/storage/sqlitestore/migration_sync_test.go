package sqlitestore

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testcheck"
)

// storeBeforeSync is a database at schema version 22 with two events and a
// file edited once, closed.
func storeBeforeSync(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cade.db")
	raw := openRaw(t, path)
	testcheck.NoError(t, migrate(context.Background(), raw, path, schemaMigrations[:22], Hooks{}))
	for _, statement := range []string{
		`INSERT INTO events (uid, occurred_at, source, content, metadata, content_hash) VALUES ('a', 0, 'git', 'um', '{}', ''), ('b', 1, 'git', 'dois', '{}', '')`,
		`INSERT INTO file_modifications (path, modified_at, size) VALUES ('/notas/a.md', 5, 7)`,
	} {
		if _, err := raw.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	raw.Close()
	return path
}

func changeNumbers(t *testing.T, store *Store) map[string]int64 {
	t.Helper()
	rows, err := store.db.Query(`SELECT uid, seq FROM event_changes JOIN events ON events.id = event_id`)
	testcheck.NoError(t, err)
	defer rows.Close()
	numbers := map[string]int64{}
	for rows.Next() {
		var uid string
		var seq int64
		testcheck.NoError(t, rows.Scan(&uid, &seq))
		numbers[uid] = seq
	}
	return numbers
}

func TestSyncMigrationNumbersWhatIsStoredAndKeepsUIDs(t *testing.T) {
	path := storeBeforeSync(t)
	var backups []string
	store, err := OpenWithHooks(context.Background(), path, Hooks{BackupCreated: func(p string) { backups = append(backups, p) }})
	testcheck.NoError(t, err)
	defer store.Close()
	if numbers := changeNumbers(t, store); len(numbers) != 2 || numbers["a"] >= numbers["b"] {
		t.Fatalf("expected both events numbered in order, got %v", numbers)
	}
	edits, err := store.FileModificationsBetween(context.Background(), time.UnixMilli(0), time.UnixMilli(10))
	if err != nil || len(edits) != 1 || edits[0].Path != "/notas/a.md" || edits[0].Size != 7 || edits[0].Computer.ID != "" {
		t.Fatalf("expected the edit kept as of this computer, got %+v (err %v)", edits, err)
	}
	if len(backups) != 1 {
		t.Fatalf("expected one copy before rewriting a table, got %v", backups)
	}
}

func TestEachDatabaseHasItsOwnInstallationID(t *testing.T) {
	first, _ := openTestStore(t).setting(context.Background(), installationIDSettingKey)
	second, _ := openTestStore(t).setting(context.Background(), installationIDSettingKey)
	if len(first) != 32 || first == second {
		t.Fatalf("expected two random ids of 32 characters, got %q and %q", first, second)
	}
}

func TestEveryWriteToAnEventTakesANewNumber(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	mustSave(t, store, fileVersionEvent("/notas/a.md", "a", fileDay), []float32{1, 0})
	mustSave(t, store, sampleEvent("b", event.SourceGit, 0), nil)
	uid := event.StableID(event.SourceFile, "/notas/a.md")
	before := changeNumbers(t, store)
	_, err := store.MarkMissingFiles(ctx, "/notas", nil, fileDay)
	testcheck.NoError(t, err)
	after := changeNumbers(t, store)
	if after[uid] <= before["b"] || after["b"] != before["b"] {
		t.Fatalf("expected only the file renumbered, got %v then %v", before, after)
	}
	_, err = store.DeleteEvent(ctx, uid)
	testcheck.NoError(t, err)
	mustSave(t, store, sampleEvent("c", event.SourceGit, 0), nil)
	if last := changeNumbers(t, store); len(last) != 2 || last["c"] <= after[uid] {
		t.Fatalf("expected the number of a deleted event never given again, got %v after %v", last, after)
	}
}

// Two computers with the same path are two files, each with its own edits.
func TestFileEditsOfTwoComputersStayApart(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	here := fileVersionEvent("/notas/a.md", "a", fileDay)
	there := here.OnComputer(event.Computer{ID: "9f2c", Name: "notebook"})
	there.UID = event.ElsewhereUID("9f2c", here.UID)
	mustSave(t, store, here, nil)
	mustSave(t, store, there, nil)
	if edits, _ := store.FileModificationsBetween(ctx, fileDay, fileDay.Add(time.Hour)); len(edits) != 2 {
		t.Fatalf("expected one edit on each computer, got %+v", edits)
	}
	_, err := store.DeleteEvent(ctx, here.UID)
	testcheck.NoError(t, err)
	edits, _ := store.FileModificationsBetween(ctx, fileDay, fileDay.Add(time.Hour))
	if len(edits) != 1 || edits[0].Computer.ID != "9f2c" {
		t.Fatalf("expected the other computer's edit kept, got %+v", edits)
	}
}
