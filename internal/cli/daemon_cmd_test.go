package cli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/buildinfo"
	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/modeldaemon"
	"github.com/chipskein/cade/internal/pacing"
	"github.com/chipskein/cade/internal/testfakes"
)

// daemonWait bounds what a daemon in memory should do at once.
const daemonWait = 5 * time.Second

// identifyFake tells models apart by their settings alone.
func (w *fakeWorld) identifyFake(cfg config.Config) (modeldaemon.Identity, error) {
	return modeldaemon.Identity{Build: buildinfo.Info{Commit: cfg.Generation.ModelPath}}, w.identifyError
}

type daemonRun struct {
	code           int
	stdout, stderr string
}

// startDaemon runs `cade daemon run` of w until the test ends, with models of
// its own, so the loads and calls w counts are the asks'.
func startDaemon(t *testing.T, w *fakeWorld) (models *fakeWorld, ended <-chan daemonRun) {
	t.Helper()
	models = newFakeWorld()
	models.cfg, models.daemonEndpoint, models.daemonLock = w.cfg, w.daemonEndpoint, w.daemonLock
	finished := make(chan daemonRun, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		code, stdout, stderr := models.runContext(ctx, "daemon", "run")
		finished <- daemonRun{code, stdout, stderr}
	}()
	t.Cleanup(cancel)
	deadline := time.Now().Add(daemonWait)
	for {
		if _, err := modeldaemon.ReadStatus(t.Context(), w.daemonEndpoint); err == nil {
			return models, finished
		}
		if time.Now().After(deadline) {
			t.Fatal("the daemon never served")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDaemonRunServesUntilStopped(t *testing.T) {
	world := newFakeWorld()
	models, ended := startDaemon(t, world)
	code, stdout, _ := world.run("daemon", "status")
	if code != 0 || !strings.Contains(stdout, "rodando (pid 1234)") || !strings.Contains(stdout, "0 perguntas") || !strings.Contains(stdout, "10 min") {
		t.Fatalf("unexpected status %d %q", code, stdout)
	}
	// The daemon ends in real time, whatever a fake clock says.
	world.daemonClock = pacing.SystemClock{}
	if code, stdout, stderr := world.run("daemon", "stop"); code != 0 || !strings.Contains(stdout, "Daemon encerrado") {
		t.Fatalf("expected the daemon ended, got %d %q %q", code, stdout, stderr)
	}
	run := <-ended
	if run.code != 0 || !models.embedder.Closed || !models.generator.Closed || world.daemonLock.IsHeld() {
		t.Fatalf("expected a clean end with everything released, got %+v", run)
	}
}

func TestDaemonStatusSaysWhenTheConfigChanged(t *testing.T) {
	world := newFakeWorld()
	startDaemon(t, world)
	world.cfg.Generation.ModelPath = "/other.gguf"
	if _, stdout, _ := world.run("daemon", "status"); !strings.Contains(stdout, "o ask não usa este daemon") {
		t.Fatalf("expected the stale daemon reported, got %q", stdout)
	}
}

func TestDaemonStatusAndStopWithoutDaemon(t *testing.T) {
	for _, command := range []string{"status", "stop"} {
		if code, stdout, _ := newFakeWorld().run("daemon", command); code != 0 || stdout != "Nenhum daemon rodando.\n" {
			t.Fatalf("%s: got %d %q", command, code, stdout)
		}
	}
}

func TestDaemonStartWaitsUntilTheChildServes(t *testing.T) {
	world := newFakeWorld()
	startDaemon(t, world)
	// The child would take this lock; the daemon above already serves.
	world.daemonLock = &testfakes.FakeIngestLock{}
	code, stdout, stderr := world.run("daemon", "start")
	if code != 0 || !strings.Contains(stdout, "Daemon pronto (pid 4321)") {
		t.Fatalf("expected the daemon started, got %d %q %q", code, stdout, stderr)
	}
	want := []string{"--config", "/cfg/config.json", "daemon", "run"}
	if len(world.processes.Started) != 1 || !slices.Equal(world.processes.Started[0].Args, want) {
		t.Fatalf("expected one detached %q, got %+v", want, world.processes.Started)
	}
}

func TestDaemonStartReportsAChildThatEnds(t *testing.T) {
	code, _, stderr := newFakeWorld().run("daemon", "start")
	if code != 1 || !strings.Contains(stderr, "encerrou antes de ficar pronto") || !strings.Contains(stderr, "/state/cade/daemon.log") {
		t.Fatalf("expected the log named, got %d %q", code, stderr)
	}
}

func TestDaemonStartGivesUpOnAChildThatNeverServes(t *testing.T) {
	world := newFakeWorld()
	world.processes.AlivePIDs = []int{4321}
	if code, _, stderr := world.run("daemon", "start"); code != 1 || !strings.Contains(stderr, "não ficou pronto em 5m0s") {
		t.Fatalf("expected a time limit, got %d %q", code, stderr)
	}
}

func TestDaemonStartRefusesASecondOneAndMissingModels(t *testing.T) {
	world := newFakeWorld()
	world.daemonLock.Held = true
	if code, _, stderr := world.run("daemon", "start"); code != 1 || !strings.Contains(stderr, "já está rodando") {
		t.Fatalf("expected a second daemon refused, got %d %q", code, stderr)
	}
	world = newFakeWorld()
	world.identifyError = errors.New("no model")
	if code, _, stderr := world.run("daemon", "start"); code != 1 || !strings.Contains(stderr, "no model") || len(world.processes.Started) != 0 {
		t.Fatalf("expected nothing started without models, got %d %q", code, stderr)
	}
}

func TestDaemonRunReleasesWhatItLoadedWhenAModelFails(t *testing.T) {
	world := newFakeWorld()
	world.generatorLoadError = errors.New("out of memory")
	code, _, stderr := world.run("daemon", "run")
	if code != 1 || !strings.Contains(stderr, "out of memory") || !world.embedder.Closed || world.daemonLock.IsHeld() {
		t.Fatalf("expected the failure and everything released, got %d %q", code, stderr)
	}
}

func TestDaemonRejectsUnknownSubcommand(t *testing.T) {
	for _, args := range [][]string{{"daemon"}, {"daemon", "dance"}, {"daemon", "stop", "now"}} {
		if code, _, stderr := newFakeWorld().run(args...); code != 1 || !strings.Contains(stderr, "use cade daemon start") {
			t.Fatalf("%q: got %d %q", args, code, stderr)
		}
	}
}
