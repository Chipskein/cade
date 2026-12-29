package sqlitestore

import (
	"bytes"
	"context"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

func changesOf(t *testing.T, store *Store, request storage.ChangeRequest) storage.ChangePage {
	t.Helper()
	page, err := store.Changes(context.Background(), request)
	testcheck.NoError(t, err)
	return page
}

func TestChangesOfASourceComeInPagesOldestFirst(t *testing.T) {
	store := openTestStore(t)
	for _, uid := range []string{"a", "b", "c"} {
		mustSave(t, store, sampleEvent(uid, event.SourceGit, 0), nil)
	}
	mustSave(t, store, sampleEvent("t", event.SourceTeams, 0), nil)
	first := changesOf(t, store, storage.ChangeRequest{Stream: "git", For: "p", Limit: 2})
	if len(first.Events) != 2 || first.Done || first.Events[0].Event.UID != "a" {
		t.Fatalf("expected the two oldest and more to come, got %+v", first)
	}
	second := changesOf(t, store, storage.ChangeRequest{Stream: "git", After: first.Next, For: "p", Limit: 2})
	if len(second.Events) != 1 || !second.Done || second.Events[0].Event.UID != "c" {
		t.Fatalf("expected the last commit, got %+v", second)
	}
	if last, _ := store.LastChange(context.Background(), "git"); second.Next != last {
		t.Fatalf("expected the end to skip other sources' changes, got %d of %d", second.Next, last)
	}
	if none := changesOf(t, store, storage.ChangeRequest{Stream: "git", After: second.Next, For: "p", Limit: 2}); len(none.Events) != 0 || !none.Done || none.Next != second.Next {
		t.Fatalf("expected nothing new, got %+v", none)
	}
}

func TestChangesLeaveOutWhatCameFromTheComputerAsking(t *testing.T) {
	store := openTestStore(t)
	mustSave(t, store, sampleEvent("a", event.SourceGit, 0), nil)
	_, err := store.db.Exec(`UPDATE event_changes SET received_from = 'p'`)
	testcheck.NoError(t, err)
	if page := changesOf(t, store, storage.ChangeRequest{Stream: "git", For: "p", Limit: 5}); len(page.Events) != 0 {
		t.Fatalf("expected no echo, got %+v", page.Events)
	}
	if page := changesOf(t, store, storage.ChangeRequest{Stream: "git", For: "q", Limit: 5}); len(page.Events) != 1 {
		t.Fatalf("expected it passed on to a third computer, got %+v", page.Events)
	}
	if page := changesOf(t, store, storage.ChangeRequest{Stream: "git", After: storage.EverythingAgain, Again: true, For: "p", Limit: 5}); len(page.Events) != 1 {
		t.Fatalf("expected everything for a computer that lost it, got %+v", page.Events)
	}
}

func TestASyncedImageCarriesWhatWasDerivedFromIt(t *testing.T) {
	store := openTestStore(t)
	image := event.Image{SHA256: "ab", Status: event.CaptionDescribed, Description: "um gato", Model: "m", PromptVersion: 3}
	file := fileWith("/fotos/a.png", image.Metadata())
	mustSave(t, store, file, []float32{1, -0.5})
	self, _ := store.InstallationID(context.Background())
	synced := changesOf(t, store, storage.ChangeRequest{Stream: "file", For: "p", Limit: 5}).Events[0]
	if len(synced.Representations) != 1 || synced.Representations[0].Content != "um gato" || synced.Representations[0].Owner.Key != "ab" {
		t.Fatalf("expected the description, got %+v", synced.Representations)
	}
	if len(synced.Chunks) != 1 || !bytes.Equal(synced.Chunks[0].Vector, encodeInt8Vector([]float32{1, -0.5})) {
		t.Fatalf("expected the vector as stored, got %+v", synced.Chunks)
	}
	if synced.Origin.Computer.ID != self || synced.Origin.UID != file.UID || synced.Origin.Version == 0 || len(synced.FileVersions) != 1 {
		t.Fatalf("expected the file as this computer's, got %+v", synced.Origin)
	}
}

func TestForgottenEventsAreAChangeToo(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	mustSave(t, store, sampleEvent("a", event.SourceGit, 0), nil)
	file := fileVersionEvent("/notas/a.md", "a", fileDay)
	mustSave(t, store, file, nil)
	_, err := store.ForgetEvents(ctx, []string{"a", file.UID}, nil)
	testcheck.NoError(t, err)
	self, _ := store.InstallationID(ctx)
	page := changesOf(t, store, storage.ChangeRequest{Stream: storage.ForgottenStream, For: "p", Limit: 5})
	want := []storage.ForgottenEvent{{Source: "git", UID: "a"}, {Source: "file", Computer: self, UID: file.UID}}
	if len(page.Forgotten) != 2 || page.Forgotten[0] != want[0] || page.Forgotten[1] != want[1] || !page.Done {
		t.Fatalf("expected %+v, got %+v", want, page)
	}
}
