package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/localsocket"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testfakes"
)

// newAnsweringWorld finds one commit for any question.
func newAnsweringWorld() *fakeWorld {
	world := newFakeWorld()
	world.store.SearchResults = []storage.ScoredEvent{{Event: sampleCommit, Distance: 0.1}}
	world.generator.Reply = "Você corrigiu o login [1]."
	return world
}

// modelReadAsk is a question the rules do not read, so the generator plans it.
var modelReadAsk = []string{"ask", "explique o conserto do login"}

func TestAskWithDaemonPrintsWhatItPrintsWithout(t *testing.T) {
	for _, args := range [][]string{modelReadAsk, append([]string{modelReadAsk[0], "--json"}, modelReadAsk[1:]...)} {
		alone := newAnsweringWorld()
		_, want, _ := alone.run(args...)
		if alone.generatorLoads != 1 || alone.embedderLoads != 1 || !strings.Contains(want, "login") {
			t.Fatalf("expected an answer from models loaded here, got %q", want)
		}
		world := newAnsweringWorld()
		models, _ := startDaemon(t, world)
		models.generator.Reply = alone.generator.Reply
		code, got, stderr := world.run(args...)
		if code != 0 || got != want {
			t.Errorf("%q with the daemon: %d %q (%s), want %q", args, code, got, stderr, want)
		}
		if world.generatorLoads != 0 || world.embedderLoads != 0 || strings.Contains(stderr, "Carregando") {
			t.Errorf("%q: expected no model loaded here, got %d and %d", args, world.generatorLoads, world.embedderLoads)
		}
	}
}

func TestAskNoAnswerWithDaemonPrintsWhatItPrintsWithout(t *testing.T) {
	args := append([]string{"ask", "--json", "--no-answer"}, modelReadAsk[1:]...)
	_, want, _ := newAnsweringWorld().run(args...)
	world := newAnsweringWorld()
	models, _ := startDaemon(t, world)
	code, got, stderr := world.run(args...)
	if code != 0 || got != want || world.generatorLoads != 0 || world.embedderLoads != 0 || models.generator.Calls != 0 {
		t.Errorf("got %d %q (%s), want %q with no models loaded here", code, got, stderr, want)
	}
}

func TestAskLoadsItsModelsWhenTheDaemonHasOthers(t *testing.T) {
	world := newAnsweringWorld()
	models, _ := startDaemon(t, world)
	world.cfg.Generation.ModelPath = "/other.gguf"
	code, _, stderr := world.run(modelReadAsk...)
	if code != 0 || world.generatorLoads != 1 || models.generator.Calls != 0 || !strings.Contains(stderr, "o ask não usa este daemon") {
		t.Fatalf("expected its own models and a warning, got %d, %d loads, %q", code, world.generatorLoads, stderr)
	}
}

// brokenEndpoint fails every dial.
type brokenEndpoint struct {
	testfakes.FakeLocalEndpoint
	failure error
}

func (e *brokenEndpoint) Dial() (localsocket.Conn, error) { return nil, e.failure }

func TestAskSurvivesADaemonItCannotReach(t *testing.T) {
	for failure, warned := range map[error]bool{errors.New("permission denied"): true, localsocket.ErrNoListener: false, localsocket.ErrUnsupported: false} {
		world := newAnsweringWorld()
		toolkit := world.toolkit()
		toolkit.Daemon.Endpoint = &brokenEndpoint{failure: failure}
		var stdout, stderr strings.Builder
		code := Run(context.Background(), modelReadAsk, &stdout, &stderr, toolkit)
		if code != 0 || world.generatorLoads != 1 || strings.Contains(stderr.String(), "daemon não usado") != warned {
			t.Errorf("%v: got %d, %d loads, %q", failure, code, world.generatorLoads, stderr.String())
		}
	}
}
