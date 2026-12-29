package cli

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/dbkey"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/sshlink"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/storage/sqlitestore"
	"github.com/chipskein/cade/internal/testcheck"
)

// syncingComputer is a world with a real database, since what a sync does is
// what two databases end with.
type syncingComputer struct {
	*fakeWorld
	path string
}

func newSyncingComputer(t *testing.T, name string, sources ...string) syncingComputer {
	t.Helper()
	computer := syncingComputer{newFakeWorld(), filepath.Join(t.TempDir(), name+".db")}
	computer.cfg.Sync.ComputerName, computer.cfg.Sync.Sources = name, sources
	computer.openReal = func(ctx context.Context) (storage.EventStore, error) { return sqlitestore.Open(ctx, computer.path) }
	return computer
}

func (c syncingComputer) use(t *testing.T, use func(*sqlitestore.Store)) {
	t.Helper()
	store, err := sqlitestore.Open(context.Background(), c.path)
	testcheck.NoError(t, err)
	defer store.Close()
	use(store)
}

func (c syncingComputer) keep(t *testing.T, uids ...string) {
	t.Helper()
	c.use(t, func(store *sqlitestore.Store) {
		for _, uid := range uids {
			_, err := store.SaveEvent(context.Background(), event.Event{UID: uid, Source: event.SourceGit, Timestamp: cliNow, Content: "commit " + uid, Metadata: event.Metadata{}}, nil)
			testcheck.NoError(t, err)
		}
	})
}

func (c syncingComputer) count(t *testing.T) (count int) {
	t.Helper()
	c.use(t, func(store *sqlitestore.Store) {
		events, err := store.EventsBetween(context.Background(), cliNow, cliNow.AddDate(0, 0, 1))
		testcheck.NoError(t, err)
		count = len(events)
	})
	return count
}

// FakeSSH runs `cade sync answer` on Other instead of going anywhere.
type FakeSSH struct {
	Other  *fakeWorld
	Args   []string
	Stderr strings.Builder
}

func (s *FakeSSH) Start(ctx context.Context, args []string) (sshlink.Process, error) {
	s.Args = args
	there, toOther := io.Pipe()
	here, fromOther := io.Pipe()
	process := &fakeSSHProcess{PipeReader: here, out: toOther, exit: make(chan int, 1)}
	toolkit := s.Other.toolkit()
	toolkit.Stdin = there
	go func() {
		code := Run(ctx, []string{syncCommand, syncAnswerCommand}, fromOther, &s.Stderr, toolkit)
		fromOther.Close()
		there.Close()
		process.exit <- code
	}()
	return process, nil
}

type fakeSSHProcess struct {
	*io.PipeReader
	out  *io.PipeWriter
	exit chan int
}

func (p *fakeSSHProcess) Write(b []byte) (int, error) { return p.out.Write(b) }

func (p *fakeSSHProcess) Close() error {
	p.out.Close()
	_, _ = io.Copy(io.Discard, p.PipeReader)
	if code := <-p.exit; code != 0 {
		return sshlink.ExitError{Code: code}
	}
	return nil
}

// FailingSSH ends at once with Code.
type FailingSSH struct{ Code int }

func (s FailingSSH) Start(context.Context, []string) (sshlink.Process, error) {
	return failedProcess{strings.NewReader(""), io.Discard, s.Code}, nil
}

type failedProcess struct {
	io.Reader
	io.Writer
	code int
}

func (p failedProcess) Close() error { return sshlink.ExitError{Code: p.code} }

func TestSyncSSHTakesEventsBothWays(t *testing.T) {
	desktop, notebook := newSyncingComputer(t, "desktop", "git"), newSyncingComputer(t, "notebook", "git")
	desktop.keep(t, "a", "b")
	notebook.keep(t, "c")
	ssh := &FakeSSH{Other: notebook.fakeWorld}
	desktop.ssh = ssh
	code, stdout, stderr := desktop.run("sync", "ssh", "ana@notebook")
	if code != 0 || !strings.HasPrefix(stdout, "notebook: 1 evento recebido, 2 enviados.\n") || desktop.count(t) != 3 || notebook.count(t) != 3 {
		t.Fatalf("expected 3 events on both, got %d %q %q / %q", code, stdout, stderr, ssh.Stderr.String())
	}
	if desktop.runLock.Released != 1 || notebook.runLock.Released != 1 {
		t.Fatal("expected both computers to keep ingestions out during the sync")
	}
}

func TestSyncWithoutSourcesSaysNothingLeaves(t *testing.T) {
	desktop, notebook := newSyncingComputer(t, "desktop"), newSyncingComputer(t, "notebook", "git", "teams")
	desktop.keep(t, "a")
	notebook.keep(t, "c")
	ssh := &FakeSSH{Other: notebook.fakeWorld}
	desktop.ssh = ssh
	code, _, stderr := desktop.run("sync", "ssh", "notebook")
	if code != 0 || !strings.Contains(stderr, "`sync.sources` está vazio") || desktop.count(t) != 2 || notebook.count(t) != 1 {
		t.Fatalf("expected only the notebook's event to cross, got %d %q", code, stderr)
	}
	if other := ssh.Stderr.String(); !strings.Contains(other, `não tem eventos de "teams"`) || strings.Contains(other, `"git"`) {
		t.Fatalf("expected the source without events named, got %q", other)
	}
}

func TestSyncSSHAsksHereForTheKeyLockedThere(t *testing.T) {
	desktop, notebook := newSyncingComputer(t, "desktop"), newSyncingComputer(t, "notebook")
	notebook.encrypted = true
	key := []byte(strings.Repeat("k", dbkey.KeySize))
	desktop.passphrases.Lines = []string{dbkey.FormatRecoveryKey(key)}
	desktop.ssh = &FakeSSH{Other: notebook.fakeWorld}
	code, _, stderr := desktop.run("sync", "ssh", "notebook")
	if code != 0 || string(notebook.openedKey) != string(key) || !strings.Contains(desktop.passphrases.Prompts[0], "notebook") {
		t.Fatalf("expected the key typed here to open the database there, got %d %q", code, stderr)
	}
}

func TestSyncSSHExplainsHowItFailed(t *testing.T) {
	cases := map[int]string{127: "--remote-command", 255: "não conectou a notebook", 1: "terminou com código 1"}
	for exit, want := range cases {
		desktop := newSyncingComputer(t, "desktop")
		desktop.ssh = FailingSSH{Code: exit}
		if code, _, stderr := desktop.run("sync", "ssh", "notebook"); code != 1 || !strings.Contains(stderr, want) {
			t.Errorf("expected exit %d explained with %q, got %d %q", exit, want, code, stderr)
		}
	}
}

func TestSyncOfACopiedDatabaseNamesTheRepair(t *testing.T) {
	desktop, notebook := newSyncingComputer(t, "desktop"), newSyncingComputer(t, "notebook")
	notebook.path, notebook.openReal = desktop.path, desktop.openReal
	desktop.ssh = &FakeSSH{Other: notebook.fakeWorld}
	if code, _, stderr := desktop.run("sync", "ssh", "notebook"); code != 1 || !strings.Contains(stderr, "cade sync new-identity") {
		t.Fatalf("expected the repair named, got %d %q", code, stderr)
	}
}

func TestSyncRefusesWrongArguments(t *testing.T) {
	for _, args := range [][]string{{"sync"}, {"sync", "dance"}, {"sync", "ssh"}, {"sync", "answer", "x"}, {"sync", "ssh", "--", "-oProxyCommand=x"}} {
		if code, _, stderr := newFakeWorld().run(args...); code != 1 || stderr == "" {
			t.Errorf("expected %q refused, got %d %q", args, code, stderr)
		}
	}
}

func TestSyncMessagesInEnglish(t *testing.T) {
	desktop, notebook := newSyncingComputer(t, "desktop"), newSyncingComputer(t, "notebook")
	desktop.language, notebook.language = English, English
	desktop.ssh = &FakeSSH{Other: notebook.fakeWorld}
	code, stdout, stderr := desktop.run("sync", "ssh", "notebook")
	if code != 0 || stdout != "notebook: 0 events received, 0 sent.\n" {
		t.Fatalf("expected an English summary, got %d %q", code, stdout)
	}
	requireEnglish(t, stdout, stderr)
}

func TestComputerNameFallsBackToTheHost(t *testing.T) {
	world := newFakeWorld()
	env := commandEnv{toolkit: world.toolkit(), logger: newLogger(io.Discard, false)}
	if name := env.computerName(world.cfg); name != "fake-host" {
		t.Fatalf("expected the host name, got %q", name)
	}
	env.toolkit.Sync.Hostname = func() (string, error) { return "", errors.New("unknown") }
	if name := env.computerName(world.cfg); name != "" {
		t.Fatalf("expected no name, got %q", name)
	}
}
