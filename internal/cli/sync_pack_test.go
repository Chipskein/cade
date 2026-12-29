package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/storage/sqlitestore"
	"github.com/chipskein/cade/internal/testcheck"
)

// packingPair are two computers that share the package key.
func packingPair(t *testing.T) (desktop, notebook syncingComputer) {
	t.Helper()
	desktop, notebook = newSyncingComputer(t, "desktop", "git"), newSyncingComputer(t, "notebook", "git")
	_, shown, _ := desktop.run("sync", "key")
	notebook.passphrases.Lines = []string{strings.TrimSpace(shown)}
	if code, _, stderr := notebook.run("sync", "key", "--enter"); code != 0 {
		t.Fatalf("enter the key %q: %s", shown, stderr)
	}
	return desktop, notebook
}

func TestAPackageTakesTheEvents(t *testing.T) {
	desktop, notebook := packingPair(t)
	desktop.keep(t, "a", "b")
	path := filepath.Join(t.TempDir(), "p.cade")
	code, stdout, stderr := desktop.run("sync", "pack", path)
	if code != 0 || !strings.Contains(stdout, "2 eventos. No outro computador") {
		t.Fatalf("expected 2 events packed, got %d %q %q", code, stdout, stderr)
	}
	code, stdout, stderr = notebook.run("sync", "unpack", path)
	if code != 0 || !strings.HasPrefix(stdout, "desktop: 2 eventos recebidos.\n") || notebook.count(t) != 2 {
		t.Fatalf("expected 2 events unpacked, got %d %q %q", code, stdout, stderr)
	}
	if code, _, stderr := desktop.run("sync", "pack", path); code != 1 || !strings.Contains(stderr, "já existe") {
		t.Fatalf("expected the file kept, got %d %q", code, stderr)
	}
	if code, _, stderr := desktop.run("sync", "unpack", path); code != 1 || !strings.Contains(stderr, "feito neste computador") {
		t.Fatalf("expected its own package refused, got %d %q", code, stderr)
	}
}

func TestPackForAComputerByName(t *testing.T) {
	desktop, notebook := packingPair(t)
	dir := t.TempDir()
	desktop.keep(t, "a")
	desktop.run("sync", "pack", filepath.Join(dir, "1"))
	notebook.run("sync", "unpack", filepath.Join(dir, "1"))
	notebook.run("sync", "pack", filepath.Join(dir, "2"), "--to", "Desktop")
	desktop.run("sync", "unpack", filepath.Join(dir, "2"))
	desktop.keep(t, "b")
	if _, stdout, stderr := desktop.run("sync", "pack", filepath.Join(dir, "3"), "--to", "notebook"); !strings.Contains(stdout, ": 1 evento.") {
		t.Fatalf("expected only the new event, got %q %q", stdout, stderr)
	}
	if code, _, stderr := desktop.run("sync", "pack", filepath.Join(dir, "4"), "--to", "tablet"); code != 1 || !strings.Contains(stderr, `["notebook"]`) {
		t.Fatalf("expected the known computers listed, got %d %q", code, stderr)
	}
}

func TestAPackageThatCannotBeReadStoresNothing(t *testing.T) {
	desktop, notebook := packingPair(t)
	desktop.keep(t, "a")
	dir := t.TempDir()
	whole, cut, other := filepath.Join(dir, "whole"), filepath.Join(dir, "cut"), filepath.Join(dir, "other")
	desktop.run("sync", "pack", whole)
	raw, err := os.ReadFile(whole)
	testcheck.NoError(t, err)
	testcheck.NoError(t, os.WriteFile(cut, raw[:len(raw)-1], 0o600))
	testcheck.NoError(t, os.WriteFile(other, []byte("a photo of a cat"), 0o600))
	for path, want := range map[string]string{cut: "danificado", other: "não é um pacote"} {
		if code, _, stderr := notebook.run("sync", "unpack", path); code != 1 || !strings.Contains(stderr, want) || notebook.count(t) != 0 {
			t.Errorf("expected %q refused with %q, got %d %q", path, want, code, stderr)
		}
	}
	notebook.use(t, func(store *sqlitestore.Store) {
		testcheck.NoError(t, store.SetSyncSecret(context.Background(), "sync_package_key", make([]byte, 32)))
	})
	if code, _, stderr := notebook.run("sync", "unpack", whole); code != 1 || !strings.Contains(stderr, "outra chave") {
		t.Fatalf("expected the wrong key named, got %d %q", code, stderr)
	}
}

func TestTheKeyIsNeededAndStaysTheSame(t *testing.T) {
	computer := newSyncingComputer(t, "desktop", "git")
	if code, _, stderr := computer.run("sync", "pack", filepath.Join(t.TempDir(), "p")); code != 1 || !strings.Contains(stderr, "cade sync key") {
		t.Fatalf("expected the key asked for, got %d %q", code, stderr)
	}
	_, first, _ := computer.run("sync", "key")
	if _, second, _ := computer.run("sync", "key"); first == "" || first != second {
		t.Fatalf("expected one key, got %q then %q", first, second)
	}
	computer.passphrases.Lines = []string{"NOT-A-KEY"}
	if code, _, stderr := computer.run("sync", "key", "--enter"); code != 1 || strings.Contains(stderr, "NOT-A-KEY") {
		t.Fatalf("expected a typo refused without repeating it, got %d %q", code, stderr)
	}
	if _, kept, _ := computer.run("sync", "key"); kept != first {
		t.Fatalf("expected the key kept after a typo, got %q", kept)
	}
}
