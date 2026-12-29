package sqlitestore

import (
	"context"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

func TestRecordSyncKeepsTheLatestNameAndTime(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	testcheck.NoError(t, store.RecordSync(ctx, notebook, baseTime))
	testcheck.NoError(t, store.RecordSync(ctx, event.Computer{ID: notebook.ID, Name: "novo"}, baseTime.Add(time.Hour)))
	computers, err := store.Computers(ctx)
	if err != nil || len(computers) != 1 || computers[0].Name != "novo" || !computers[0].LastSyncAt.Equal(baseTime.Add(time.Hour)) {
		t.Fatalf("expected one computer with its latest name and time, got %+v (err %v)", computers, err)
	}
}

func TestAcknowledgedAndReceivedDoNotMix(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	testcheck.NoError(t, store.RecordAcknowledged(ctx, notebook.ID, map[storage.ChangeStream]int64{"git": 7}))
	acknowledged, err := store.Acknowledged(ctx, notebook.ID)
	testcheck.NoError(t, err)
	received, err := store.Received(ctx, notebook.ID)
	if err != nil || acknowledged["git"] != 7 || len(received) != 0 {
		t.Fatalf("expected 7 acknowledged and nothing received, got %v and %v (err %v)", acknowledged, received, err)
	}
}

func TestRenumberedChangesAreAllNewToTheOther(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	for _, uid := range []string{"a", "b"} {
		mustSave(t, store, sampleEvent(uid, event.SourceGit, 0), nil)
	}
	_, err := store.db.Exec(`INSERT INTO sync_cursors (computer, stream, direction, seq) VALUES (?, 'git', 'received', 40)`, notebook.ID)
	testcheck.NoError(t, err)
	testcheck.NoError(t, store.RenumberChanges(ctx, "git", 100, notebook.ID))
	testcheck.NoError(t, store.RenumberChanges(ctx, storage.ForgottenStream, 5, notebook.ID))
	mustSave(t, store, sampleEvent("c", event.SourceGit, 0), nil)
	numbers := changeNumbers(t, store)
	if numbers["a"] <= 100 || numbers["b"] <= numbers["a"] || numbers["c"] <= numbers["b"] {
		t.Fatalf("expected the order kept, all after 100, got %v", numbers)
	}
	received, err := store.Received(ctx, notebook.ID)
	last, _ := store.LastChange(ctx, storage.ForgottenStream)
	if err != nil || received["git"] != storage.EverythingAgain || last != 5 {
		t.Fatalf("expected everything asked for again and forgets after 5, got %v and %d (err %v)", received, last, err)
	}
}

// The other computer got every event of the source from here and sent none, so
// there is no position to go back from.
func TestADeletedSourceIsAskedForAgainWhereItWasSent(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	mustSave(t, store, sampleEvent("a", event.SourceGit, 0), nil)
	testcheck.NoError(t, store.RecordSync(ctx, notebook, baseTime))
	_, err := store.DeleteSource(ctx, event.SourceGit)
	testcheck.NoError(t, err)
	if received, err := store.Received(ctx, notebook.ID); err != nil || received["git"] != storage.EverythingAgain {
		t.Fatalf("expected everything asked for again, got %v (err %v)", received, err)
	}
}

func TestPairingSurvivesASyncAndCanBeUndone(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	paired := storage.SyncedComputer{Computer: notebook, Address: "192.168.0.10:47124", PublicKey: []byte{1, 2}}
	testcheck.NoError(t, store.PairComputer(ctx, paired))
	testcheck.NoError(t, store.RecordSync(ctx, notebook, baseTime))
	computers, err := store.Computers(ctx)
	if err != nil || len(computers) != 1 || computers[0].Address != paired.Address || string(computers[0].PublicKey) != string(paired.PublicKey) {
		t.Fatalf("expected the pairing kept, got %+v (err %v)", computers, err)
	}
	computers[0].PublicKey = nil
	testcheck.NoError(t, store.PairComputer(ctx, computers[0]))
	if computers, _ = store.Computers(ctx); computers[0].PublicKey != nil || !computers[0].LastSyncAt.Equal(baseTime) {
		t.Fatalf("expected only the key gone, got %+v", computers)
	}
}
