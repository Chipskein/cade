package cli

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage/sqlitestore"
	"github.com/chipskein/cade/internal/testcheck"
)

func TestSyncComputesHereTheVectorsThatDidNotCome(t *testing.T) {
	desktop, notebook := newSyncingComputer(t, "desktop", "git"), newSyncingComputer(t, "notebook", "git")
	desktop.keep(t, "a")
	notebook.keep(t, "b")
	desktop.ssh = &FakeSSH{Other: notebook.fakeWorld}
	code, stdout, stderr := desktop.run("sync", "ssh", "notebook")
	if code != 0 || !strings.Contains(stdout, "vetores calculados: 2 eventos.") || desktop.embedderLoads != 1 {
		t.Fatalf("expected both events embedded, got %d %q %q", code, stdout, stderr)
	}
	if started := notebook.processes.Started; len(started) != 1 || !slices.Equal(started[0].Args[2:], []string{"sync", "embed"}) || notebook.embedderLoads != 0 {
		t.Fatalf("expected the notebook to embed in the background, got %+v", started)
	}
	if code, _, _ := desktop.run("sync", "embed"); code != 0 || desktop.embedderLoads != 1 {
		t.Fatalf("expected no model loaded with nothing missing, got %d loads", desktop.embedderLoads)
	}
}

func TestSyncStatusListsTheOtherComputers(t *testing.T) {
	desktop, notebook := newSyncingComputer(t, "desktop", "git"), newSyncingComputer(t, "notebook")
	_, before, _ := desktop.run("sync", "status")
	if !strings.Contains(before, "este computador: desktop, envia git\n") || !strings.Contains(before, "nenhum outro computador") {
		t.Fatalf("expected no other computer yet, got %q", before)
	}
	desktop.keep(t, "a")
	desktop.ssh = &FakeSSH{Other: notebook.fakeWorld}
	desktop.run("sync", "ssh", "notebook")
	desktop.keep(t, "b")
	_, after, _ := desktop.run("sync", "status")
	if !strings.Contains(after, "notebook: sincronizado em "+cliNow.Local().Format(statusTimeLayout)) || !strings.Contains(after, "1 evento sem vetor") {
		t.Fatalf("expected the notebook and the missing vector, got %q", after)
	}
}

func TestNewIdentityLetsACopySync(t *testing.T) {
	desktop := newSyncingComputer(t, "desktop", "file")
	desktop.use(t, func(store *sqlitestore.Store) {
		_, err := store.SaveEvent(context.Background(), event.Event{UID: "f", Source: event.SourceFile, Timestamp: cliNow, Content: "notas", Metadata: event.Metadata{"path": "/home/ana/n.md"}}, nil)
		testcheck.NoError(t, err)
	})
	copied := newSyncingComputer(t, "notebook", "file")
	raw, err := os.ReadFile(desktop.path)
	testcheck.NoError(t, err)
	testcheck.NoError(t, os.WriteFile(copied.path, raw, 0o600))
	if code, _, _ := copied.run("sync", "new-identity"); code != 1 {
		t.Fatalf("expected the original's name asked for, got %d", code)
	}
	code, stdout, stderr := copied.run("sync", "new-identity", "desktop", "--yes")
	if code != 0 || !strings.Contains(stdout, "1 arquivo passou a ser de desktop") {
		t.Fatalf("expected the file given back, got %d %q %q", code, stdout, stderr)
	}
	desktop.ssh = &FakeSSH{Other: copied.fakeWorld}
	if code, _, stderr := desktop.run("sync", "ssh", "notebook"); code != 0 || desktop.count(t) != 1 || copied.count(t) != 1 {
		t.Fatalf("expected one file on both, got %d %q (%d and %d)", code, stderr, desktop.count(t), copied.count(t))
	}
}
