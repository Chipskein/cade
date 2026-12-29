package sqlitestore

import (
	"context"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

func TestNewIdentityMakesTheFilesTheOriginals(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	original, err := store.InstallationID(ctx)
	testcheck.NoError(t, err)
	kept := event.Event{UID: "kept", Source: event.SourceFile, Timestamp: baseTime, Content: "notas", Metadata: event.Metadata{"path": "/home/ana/notas.md"}}
	forgotten := event.Event{UID: "gone", Source: event.SourceFile, Timestamp: baseTime, Content: "rascunho", Metadata: event.Metadata{"path": "/home/ana/rascunho.md"}}
	mustSave(t, store, kept, nil)
	mustSave(t, store, forgotten, nil)
	mustSave(t, store, sampleEvent("commit", event.SourceGit, 0), nil)
	_, err = store.DeleteEvent(ctx, "gone")
	testcheck.NoError(t, err)
	testcheck.NoError(t, store.RecordAcknowledged(ctx, "third", map[storage.ChangeStream]int64{"git": 3}))
	testcheck.NoError(t, store.PairComputer(ctx, storage.SyncedComputer{Computer: notebook, PublicKey: []byte{1}}))
	testcheck.NoError(t, store.SetSyncSecret(ctx, storage.NetworkKey, []byte{2}))

	moved, err := store.ReplaceInstallationID(ctx, "desktop")
	if err != nil || moved != 1 {
		t.Fatalf("expected one file moved, got %d (err %v)", moved, err)
	}
	fresh, err := store.InstallationID(ctx)
	if err != nil || fresh == original || fresh == "" {
		t.Fatalf("expected an id of its own, got %q (err %v)", fresh, err)
	}
	files, err := store.Changes(ctx, storage.ChangeRequest{Stream: "file", Again: true, Limit: 9})
	if err != nil || len(files.Events) != 1 || files.Events[0].Event.UID != event.ElsewhereUID(original, "kept") || files.Events[0].Event.FilePlace() != "desktop:/home/ana/notas.md" {
		t.Fatalf("expected the file on the desktop, got %+v (err %v)", files.Events, err)
	}
	page, err := store.Changes(ctx, storage.ChangeRequest{Stream: storage.ForgottenStream, For: "third", Limit: 9})
	if err != nil || len(page.Forgotten) != 1 || page.Forgotten[0].Computer != original || page.Forgotten[0].UID != "gone" {
		t.Fatalf("expected the forget to stay about the desktop's file, got %+v (err %v)", page.Forgotten, err)
	}
	if acknowledged, _ := store.Acknowledged(ctx, "third"); len(acknowledged) != 0 {
		t.Fatalf("expected nothing acknowledged to the new id, got %v", acknowledged)
	}
	secret, _ := store.SyncSecret(ctx, storage.NetworkKey)
	computers, err := store.Computers(ctx)
	if err != nil || secret != nil || len(computers) != 2 || computers[0].PublicKey != nil || computers[1].PublicKey != nil {
		t.Fatalf("expected the original's key and pairings gone, got %d bytes and %+v (err %v)", len(secret), computers, err)
	}
}

func TestForgottenOnlyHereLeavesOutWhatIsSynced(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	mustSave(t, store, sampleEvent("a", event.SourceGit, 0), nil)
	_, err := store.DeleteEvent(ctx, "a")
	testcheck.NoError(t, err)
	_, err = store.db.Exec(`INSERT INTO forgotten_events (uid, forgotten_at) VALUES ('old', 1)`)
	testcheck.NoError(t, err)
	if count, err := store.ForgottenOnlyHere(ctx); err != nil || count != 1 {
		t.Fatalf("expected only the forget from before sync, got %d (err %v)", count, err)
	}
}
