package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

func syncedPair(t *testing.T) (desktop, notebook syncingComputer) {
	t.Helper()
	desktop, notebook = newSyncingComputer(t, "desktop", "git"), newSyncingComputer(t, "notebook", "git")
	desktop.keep(t, "a", "b")
	desktop.ssh = &FakeSSH{Other: notebook.fakeWorld}
	if code, _, stderr := desktop.run("sync", "ssh", "notebook"); code != 0 {
		t.Fatalf("sync the pair: %s", stderr)
	}
	return desktop, notebook
}

func TestForgettingASourceIsOnlyHereAndComesBack(t *testing.T) {
	desktop, notebook := syncedPair(t)
	code, _, stderr := desktop.run("forget", "git")
	if code != 0 || !strings.Contains(stderr, "cade forget git --everywhere") || desktop.count(t) != 0 {
		t.Fatalf("expected the reach explained, got %d %q", code, stderr)
	}
	desktop.run("sync", "ssh", "notebook")
	if desktop.count(t) != 2 || notebook.count(t) != 2 {
		t.Fatalf("expected the source back from the notebook, got %d and %d", desktop.count(t), notebook.count(t))
	}
}

func TestForgettingASourceEverywhereReachesTheOther(t *testing.T) {
	desktop, notebook := syncedPair(t)
	code, stdout, stderr := desktop.run("forget", "git", "--everywhere", "--yes")
	if code != 0 || !strings.Contains(stdout, "git: 2 eventos removidos.") || !strings.Contains(stderr, "quando sincronizarem") {
		t.Fatalf("expected 2 forgotten, got %d %q %q", code, stdout, stderr)
	}
	desktop.run("sync", "ssh", "notebook")
	if desktop.count(t) != 0 || notebook.count(t) != 0 {
		t.Fatalf("expected none left, got %d and %d", desktop.count(t), notebook.count(t))
	}
	if _, stdout, _ := desktop.run("forget", "git", "--everywhere"); !strings.Contains(stdout, "git: 0 eventos removidos.") {
		t.Fatalf("expected nothing left to ask about, got %q", stdout)
	}
}

func TestForgetEverywhereAsksFirst(t *testing.T) {
	world := newFakeWorld()
	world.store.Events = []event.Event{sampleCommit}
	if code, _, stderr := world.run("forget", "git", "--everywhere"); code != 1 || !strings.Contains(stderr, "--yes") || len(world.store.Events) != 1 {
		t.Fatalf("expected a confirmation required, got %d %q", code, stderr)
	}
}

func TestDoctorShowsTheLastSyncs(t *testing.T) {
	world := newFakeWorld()
	world.database.SyncedComputers = []storage.SyncedComputer{{Computer: event.Computer{ID: "9f", Name: "notebook"}, LastSyncAt: cliNow.Add(-72 * time.Hour)}}
	if _, stdout, _ := world.run("doctor"); !strings.Contains(stdout, "notebook: sincronizado em") || !strings.Contains(stdout, "há 3 dias") {
		t.Fatalf("expected the notebook's last sync, got %q", stdout)
	}
}

func TestForgettingEveryFaceSaysItIsOnlyHere(t *testing.T) {
	desktop, _ := syncedPair(t)
	if code, _, stderr := desktop.run("faces", "forget", "--yes"); code != 0 || !strings.Contains(stderr, "nos outros também") {
		t.Fatalf("expected the reach told, got %d %q", code, stderr)
	}
}

func TestFacesCrossOnlyWithTheirOwnSetting(t *testing.T) {
	cfg := newFakeWorld().cfg
	cfg.Sources.Faces = true
	if model := syncedFaceModel(cfg); model != "" {
		t.Fatalf("expected sources.faces alone to keep them here, got %q", model)
	}
	cfg.Sync.Faces = true
	if model := syncedFaceModel(cfg); model != cfg.Faces.ModelName() {
		t.Fatalf("expected the model of the faces here, got %q", model)
	}
}
