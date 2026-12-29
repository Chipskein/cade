package modeldaemon

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/buildinfo"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/localsocket"
	"github.com/chipskein/cade/internal/testfakes"
)

// answerLimit is how long a daemon in memory may take before a test fails.
const answerLimit = 5 * time.Second

// forgettingGenerator counts ForgetPrompt and can block until interrupted.
type forgettingGenerator struct {
	testfakes.FakeGenerator
	forgotten int
	// started, when set, makes Generate wait for ctx after closing it.
	started chan struct{}
}

func (g *forgettingGenerator) ForgetPrompt() { g.forgotten++ }

func (g *forgettingGenerator) Generate(ctx context.Context, messages []llm.ChatMessage, maxTokens int, progress llm.GenerationProgress) (string, error) {
	if g.started != nil {
		close(g.started)
		<-ctx.Done()
	}
	return g.FakeGenerator.Generate(ctx, messages, maxTokens, progress)
}

var testIdentity = Identity{Build: buildinfo.Info{Commit: "abc"}}

type runningDaemon struct {
	endpoint  *testfakes.FakeLocalEndpoint
	generator *forgettingGenerator
	embedder  *testfakes.FakeEmbedder
	timers    *fakeTimers
	ended     chan error
}

func startDaemon(t *testing.T, generator *forgettingGenerator) *runningDaemon {
	t.Helper()
	d := &runningDaemon{endpoint: &testfakes.FakeLocalEndpoint{}, generator: generator,
		embedder: &testfakes.FakeEmbedder{}, timers: &fakeTimers{}, ended: make(chan error, 1)}
	server := NewServer(Options{Models: Models{Embedder: d.embedder, Generator: generator}, Identity: testIdentity,
		PID: 42, IdleLimit: time.Minute, After: d.timers.after, Now: time.Now})
	listener, _ := d.endpoint.Listen()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { d.ended <- server.Serve(ctx, listener) }()
	return d
}

func (d *runningDaemon) connect(t *testing.T) *Session {
	t.Helper()
	session, err := Connect(t.Context(), d.endpoint, testIdentity)
	if err != nil {
		t.Fatalf("expected a session, got %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func (d *runningDaemon) waitEnd(t *testing.T) {
	t.Helper()
	select {
	case err := <-d.ended:
		if err != nil {
			t.Fatalf("expected a clean end, got %v", err)
		}
	case <-time.After(answerLimit):
		t.Fatal("the daemon did not end")
	}
}

func TestSessionAnswersAsTheModelsDo(t *testing.T) {
	invalidUTF8 := "caf\xe9 <b> "
	d := startDaemon(t, &forgettingGenerator{FakeGenerator: testfakes.FakeGenerator{Reply: invalidUTF8 + "fim", StructuredReply: `{"a": 1}`}})
	session := d.connect(t)
	if vector, err := session.Embed("texto"); err != nil || !slices.Equal(vector, []float32{5, 1}) {
		t.Fatalf("Embed = %v (err %v), want [5 1]", vector, err)
	}
	var pieces strings.Builder
	prompts := 0
	progress := llm.GenerationProgress{TokenGenerated: func(piece string) { pieces.WriteString(piece) }, PromptProcessed: func(int, int) { prompts++ }}
	reply, err := session.Generate(t.Context(), []llm.ChatMessage{{Role: llm.RoleUser, Content: invalidUTF8}}, 8, progress)
	if err != nil || reply != invalidUTF8+"fim" || pieces.String() != reply || prompts != 1 {
		t.Fatalf("Generate = %q, streamed %q, %d prompt reports (err %v)", reply, pieces.String(), prompts, err)
	}
	if got := d.generator.LastMessages[0].Content; got != invalidUTF8 {
		t.Fatalf("the model read %q, want the bytes sent, %q", got, invalidUTF8)
	}
	if plan, err := session.GenerateStructured(t.Context(), nil, 8, "root ::= x"); err != nil || plan != `{"a": 1}` || d.generator.Grammars[0] != "root ::= x" {
		t.Fatalf("GenerateStructured = %q with grammars %q (err %v)", plan, d.generator.Grammars, err)
	}
}

func TestAnAskWaitsItsTurnAndFindsAnEmptyPrompt(t *testing.T) {
	d := startDaemon(t, &forgettingGenerator{})
	first := d.connect(t)
	served := make(chan *Session, 1)
	go func() {
		second, err := Connect(context.Background(), d.endpoint, testIdentity)
		if err != nil {
			t.Errorf("expected the second ask served, got %v", err)
		}
		served <- second
	}()
	select {
	case <-served:
		t.Fatal("expected the second ask to wait for the first")
	case <-time.After(20 * time.Millisecond):
	}
	first.Close()
	second := <-served
	if d.generator.forgotten != 1 {
		t.Fatalf("expected the prompt emptied once before the second ask, got %d", d.generator.forgotten)
	}
	second.Close()
}

func TestConnectRefusesOtherModelsAndNoDaemon(t *testing.T) {
	d := startDaemon(t, &forgettingGenerator{})
	if _, err := Connect(t.Context(), d.endpoint, Identity{}); !errors.Is(err, ErrOtherModels) {
		t.Fatalf("expected ErrOtherModels, got %v", err)
	}
	if _, err := Connect(t.Context(), &testfakes.FakeLocalEndpoint{}, testIdentity); !errors.Is(err, localsocket.ErrNoListener) {
		t.Fatalf("expected ErrNoListener, got %v", err)
	}
}

func TestInterruptingAnAskStopsItsGeneration(t *testing.T) {
	d := startDaemon(t, &forgettingGenerator{started: make(chan struct{})})
	session := d.connect(t)
	ctx, interrupt := context.WithCancel(t.Context())
	go func() { <-d.generator.started; interrupt() }()
	if _, err := session.Generate(ctx, nil, 8, llm.GenerationProgress{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	d.connect(t) // only possible once the interrupted ask gave the models back
}

func TestModelFailureReachesTheAsk(t *testing.T) {
	d := startDaemon(t, &forgettingGenerator{FakeGenerator: testfakes.FakeGenerator{FailWith: errors.New("context is full")}})
	if _, err := d.connect(t).Generate(t.Context(), nil, 8, llm.GenerationProgress{}); err == nil || !strings.Contains(err.Error(), "context is full") {
		t.Fatalf("expected the model's failure, got %v", err)
	}
}

func TestModelRequestBeforeAskIsRefused(t *testing.T) {
	d := startDaemon(t, &forgettingGenerator{})
	session, err := openSession(t.Context(), d.endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.Embed("x"); err == nil || !strings.Contains(err.Error(), `"embed" before "ask"`) || len(d.embedder.Inputs) != 0 {
		t.Fatalf("expected the request refused, got %v", err)
	}
}

func TestStatusCountsAsksWithoutWaiting(t *testing.T) {
	d := startDaemon(t, &forgettingGenerator{})
	d.connect(t)
	status, err := ReadStatus(t.Context(), d.endpoint)
	if err != nil || status.PID != 42 || status.Asks != 1 || status.IdleLimit != time.Minute || status.Identity != testIdentity {
		t.Fatalf("unexpected status %+v (err %v)", status, err)
	}
}

func TestStopEndsTheDaemonAndTheAskInProgress(t *testing.T) {
	d := startDaemon(t, &forgettingGenerator{started: make(chan struct{})})
	session := d.connect(t)
	asked := make(chan error, 1)
	go func() {
		_, err := session.Generate(context.Background(), nil, 8, llm.GenerationProgress{})
		asked <- err
	}()
	<-d.generator.started
	if err := RequestStop(t.Context(), d.endpoint); err != nil {
		t.Fatalf("expected the stop accepted, got %v", err)
	}
	d.waitEnd(t)
	if err := <-asked; err == nil {
		t.Fatal("expected the ask in progress to fail")
	}
	if _, err := ReadStatus(t.Context(), d.endpoint); !errors.Is(err, localsocket.ErrNoListener) {
		t.Fatalf("expected ErrNoListener after the stop, got %v", err)
	}
}

func TestDaemonEndsWhenIdle(t *testing.T) {
	d := startDaemon(t, &forgettingGenerator{})
	session := d.connect(t)
	session.Close()
	d.connect(t).Close()
	// The daemon sees the closed connection a moment later.
	deadline := time.Now().Add(answerLimit)
	for !d.timers.expireLast() {
		if time.Now().After(deadline) {
			t.Fatal("the daemon never became idle")
		}
		time.Sleep(time.Millisecond)
	}
	d.waitEnd(t)
}
