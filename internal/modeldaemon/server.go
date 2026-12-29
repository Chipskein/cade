package modeldaemon

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/localsocket"
)

// Generator is a loaded generation model that can go back to the state it
// had when loaded.
type Generator interface {
	llm.Generator
	llm.StructuredGenerator
	ForgetPrompt()
}

// Models are what the daemon keeps loaded.
type Models struct {
	Embedder  llm.Embedder
	Generator Generator
}

// Status is what `cade daemon status` shows.
type Status struct {
	PID       int           `json:"pid"`
	StartedAt time.Time     `json:"started_at"`
	IdleLimit time.Duration `json:"idle_limit"`
	Asks      int64         `json:"asks"`
	Identity  Identity      `json:"identity"`
}

// Options set up a Server.
type Options struct {
	Models   Models
	Identity Identity
	PID      int
	// IdleLimit ends the daemon after this long without an ask; 0 never.
	IdleLimit time.Duration
	After     AfterFunc
	Now       func() time.Time
}

// Server lends the models to one ask at a time.
type Server struct {
	models   Models
	identity Identity
	status   Status
	asks     atomic.Int64
	idle     *idleWatch
	// turn holds one token, taken by the ask being served: the generator has
	// a single prompt memory.
	turn chan struct{}
	stop context.CancelFunc
}

// NewServer prepares a Server; Serve runs it.
func NewServer(options Options) *Server {
	return &Server{
		models:   options.Models,
		identity: options.Identity,
		status:   Status{PID: options.PID, StartedAt: options.Now(), IdleLimit: options.IdleLimit, Identity: options.Identity},
		idle:     &idleWatch{limit: options.IdleLimit, after: options.After},
		turn:     make(chan struct{}, 1),
	}
}

// Serve accepts connections until ctx ends, a client asks it to stop or no
// ask comes for the idle limit. It returns once no conversation uses the
// models, which the caller may then close.
//
//	err := modeldaemon.NewServer(options).Serve(ctx, listener)
func (s *Server) Serve(ctx context.Context, listener localsocket.Listener) error {
	ctx, s.stop = context.WithCancel(ctx)
	s.idle.expire = s.stop
	var conversations sync.WaitGroup
	defer conversations.Wait()
	defer s.stop()
	closed := closeOnEnd(ctx, listener)
	defer closed()
	s.idle.start()
	for {
		conn, err := listener.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		conversations.Go(func() { s.converse(ctx, conn) })
	}
}

type closer interface{ Close() error }

// closeOnEnd closes what a call may be blocked on as soon as ctx ends. The
// returned function closes it now, if ctx has not ended yet. The peer sees
// a close either way, so a failed one leaves nothing to report.
func closeOnEnd(ctx context.Context, resource closer) (closeNow func()) {
	stop := context.AfterFunc(ctx, func() { _ = resource.Close() })
	return func() {
		if stop() {
			_ = resource.Close()
		}
	}
}
