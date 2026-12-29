package cli

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/lanlink"
	"github.com/chipskein/cade/internal/testcheck"
)

const fakeLANAddress = "192.168.0.10"

// FakeLAN has one listener, on a free loopback port, and takes every call to
// it. Dialed counts the calls.
type FakeLAN struct {
	listening chan string
	Dialed    int
	Listened  int
}

func newFakeLAN() *FakeLAN { return &FakeLAN{listening: make(chan string, 1)} }

func (f *FakeLAN) Dial(ctx context.Context, _ netip.AddrPort) (net.Conn, error) {
	f.Dialed++
	select {
	case address := <-f.listening:
		f.listening <- address
		return new(net.Dialer).DialContext(ctx, "tcp", address)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (f *FakeLAN) Listen(ctx context.Context, _ int) (net.Listener, error) {
	f.Listened++
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	if err == nil {
		f.listening <- listener.Addr().String()
	}
	return listener, err
}

func (f *FakeLAN) Addresses() ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr(fakeLANAddress), netip.MustParseAddr("127.0.0.1")}, nil
}

type commandOutcome struct {
	code           int
	stdout, stderr string
}

// inBackground runs a command of a computer until it ends or stop is called.
func inBackground(world *fakeWorld, args ...string) (ended <-chan commandOutcome, stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan commandOutcome, 1)
	go func() {
		code, stdout, stderr := world.runContext(ctx, args...)
		done <- commandOutcome{code, stdout, stderr}
	}()
	return done, cancel
}

// lanPair are two computers with keys of their own; each command that listens
// gets a network of its own.
func lanPair(t *testing.T) (desktop, notebook syncingComputer) {
	t.Helper()
	desktop, notebook = newSyncingComputer(t, "desktop", "git"), newSyncingComputer(t, "notebook", "git")
	desktop.drawn, notebook.drawn = "d", "n"
	return desktop, notebook
}

func (c syncingComputer) shareLANWith(other syncingComputer) *FakeLAN {
	lan := newFakeLAN()
	c.lan, other.lan = lan, lan
	return lan
}

// pairThem pairs with the code the notebook's random source draws.
func pairThem(t *testing.T, desktop, notebook syncingComputer) (called, answered commandOutcome) {
	t.Helper()
	desktop.shareLANWith(notebook)
	waiting, stop := inBackground(notebook.fakeWorld, "sync", "lan", "pair")
	defer stop()
	desktop.passphrases.Lines = []string{lanlink.Code(strings.Repeat("n", 10)).String()}
	code, stdout, stderr := desktop.run("sync", "lan", "pair", fakeLANAddress)
	return commandOutcome{code, stdout, stderr}, <-waiting
}

func TestPairThenSyncOverTheLocalNetwork(t *testing.T) {
	desktop, notebook := lanPair(t)
	desktop.keep(t, "a")
	notebook.keep(t, "b")
	called, answered := pairThem(t, desktop, notebook)
	if called.code != 0 || !strings.Contains(called.stdout, "pareado com notebook") || answered.code != 0 || !strings.Contains(answered.stdout, "pareado com desktop") {
		t.Fatalf("expected both paired, got %+v and %+v", called, answered)
	}
	if !strings.Contains(answered.stdout, "cade sync lan pair "+fakeLANAddress) || strings.Contains(answered.stdout, "127.0.0.1") {
		t.Fatalf("expected the address to type shown, got %q", answered.stdout)
	}
	desktop.shareLANWith(notebook)
	listening, stop := inBackground(notebook.fakeWorld, "sync", "lan", "listen")
	code, stdout, stderr := desktop.run("sync", "lan", "notebook")
	stop()
	served := <-listening
	if code != 0 || !strings.HasPrefix(stdout, "notebook: 1 evento recebido, 1 enviado.") || served.code != 0 {
		t.Fatalf("expected one event each way, got %d %q %q and %+v", code, stdout, stderr, served)
	}
	if desktop.count(t) != 2 || notebook.count(t) != 2 {
		t.Fatalf("expected 2 events on both, got %d and %d", desktop.count(t), notebook.count(t))
	}
}

func TestPairingWithAWrongCodeKeepsWaiting(t *testing.T) {
	desktop, notebook := lanPair(t)
	desktop.shareLANWith(notebook)
	waiting, stop := inBackground(notebook.fakeWorld, "sync", "lan", "pair")
	defer stop()
	desktop.passphrases.Lines = []string{lanlink.Code(strings.Repeat("x", 10)).String(), lanlink.Code(strings.Repeat("n", 10)).String()}
	if code, _, stderr := desktop.run("sync", "lan", "pair", fakeLANAddress); code != 1 || !strings.Contains(stderr, "códigos não batem") {
		t.Fatalf("expected the wrong code refused, got %d %q", code, stderr)
	}
	if code, _, stderr := desktop.run("sync", "lan", "pair", fakeLANAddress); code != 0 {
		t.Fatalf("expected the right code to work after a typo, got %d %q", code, stderr)
	}
	if answered := <-waiting; !strings.Contains(answered.stderr, "código errado") {
		t.Fatalf("expected the refusal shown, got %+v", answered)
	}
}

func TestAnUnpairedComputerIsNotLetIn(t *testing.T) {
	desktop, notebook := lanPair(t)
	pairThem(t, desktop, notebook)
	if code, stdout, stderr := notebook.run("sync", "lan", "unpair", "desktop"); code != 0 || !strings.Contains(stdout, "não entra mais") {
		t.Fatalf("expected it unpaired, got %d %q", code, stderr)
	}
	desktop.shareLANWith(notebook)
	listening, stop := inBackground(notebook.fakeWorld, "sync", "lan", "listen")
	code, _, stderr := desktop.run("sync", "lan", "notebook")
	stop()
	if served := <-listening; code != 1 || !strings.Contains(stderr, "pareie de novo") || !strings.Contains(served.stderr, "não está pareado") {
		t.Fatalf("expected it refused on both sides, got %d %q and %+v", code, stderr, served)
	}
}

func TestAComputerThatIsIngestingSaysSo(t *testing.T) {
	desktop, notebook := lanPair(t)
	pairThem(t, desktop, notebook)
	desktop.shareLANWith(notebook)
	release, err := notebook.runLock.Acquire()
	testcheck.NoError(t, err)
	defer release()
	listening, stop := inBackground(notebook.fakeWorld, "sync", "lan", "listen")
	code, _, stderr := desktop.run("sync", "lan", "notebook")
	stop()
	if <-listening; code != 1 || !strings.Contains(stderr, "outra ingestão está rodando") {
		t.Fatalf("expected the other computer's reason, got %d %q", code, stderr)
	}
}

func TestSyncWithAComputerNotPaired(t *testing.T) {
	desktop, notebook := syncedPair(t)
	desktop.shareLANWith(notebook)
	if code, _, stderr := desktop.run("sync", "lan", "notebook"); code != 1 || !strings.Contains(stderr, "não está pareado") {
		t.Fatalf("expected the pairing asked for, got %d %q", code, stderr)
	}
	if code, _, stderr := desktop.run("sync", "lan", "pair", "8.8.8.8"); code != 1 || !strings.Contains(stderr, "local network") {
		t.Fatalf("expected a public address refused, got %d %q", code, stderr)
	}
}

func TestTheCodeIsTypedOnATerminal(t *testing.T) {
	desktop, _ := lanPair(t)
	desktop.passphrases.Absent = true
	if code, _, stderr := desktop.run("sync", "lan", "pair", fakeLANAddress); code != 1 || !strings.Contains(stderr, "em um terminal") {
		t.Fatalf("expected a terminal asked for, got %d %q", code, stderr)
	}
}

// Every command but `cade sync lan` works without the network: PRIVACY
// promises that nothing else opens a connection (#124).
func TestNoOtherCommandUsesTheNetwork(t *testing.T) {
	arguments := map[string][]string{
		"ingest": {"all"}, "timeline": {"hoje"}, "ask": {"o que fiz?"}, "forget": {"git"}, "tasks": {"hoje"}, "faces": {}, "daemon": {"status"},
	}
	for name := range subcommands() {
		if name == syncCommand {
			continue
		}
		world, lan := newFakeWorld(), newFakeLAN()
		world.lan = lan
		world.run(append([]string{name}, arguments[name]...)...)
		if lan.Dialed+lan.Listened != 0 {
			t.Errorf("cade %s used the network", name)
		}
	}
	for _, args := range [][]string{{"status"}, {"embed"}, {"key"}, {"pack", t.TempDir() + "/p"}, {"ssh", "notebook"}} {
		computer, lan := newSyncingComputer(t, "desktop", "git"), newFakeLAN()
		computer.lan, computer.ssh = lan, FailingSSH{Code: 255}
		computer.run(append([]string{syncCommand}, args...)...)
		if lan.Dialed+lan.Listened != 0 {
			t.Errorf("cade sync %v used the network", args)
		}
	}
}
