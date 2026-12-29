package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/localsocket"
	"github.com/chipskein/cade/internal/modeldaemon"
)

// borrowModels connects to the daemon on the first model the ask needs, and
// uses it for both. Without a daemon that would give the same answer, the
// ask loads its own models: the daemon only ever saves time (#109).
func (m *askModels) borrowModels(ctx context.Context) error {
	if m.daemonTried {
		return nil
	}
	m.daemonTried = true
	session, err := m.env.connectDaemon(ctx, m)
	if session == nil || err != nil {
		return err
	}
	m.embedder, m.generator = session, session
	return nil
}

// connectDaemon returns no session, and no error, when the ask should load
// its own models.
func (env commandEnv) connectDaemon(ctx context.Context, m *askModels) (*modeldaemon.Session, error) {
	tools := env.toolkit.Daemon
	if tools.Endpoint == nil {
		return nil, nil
	}
	identity, err := tools.Identify(m.cfg)
	if err != nil {
		// Loading the model reports what is wrong with it.
		return nil, nil
	}
	session, err := modeldaemon.Connect(ctx, tools.Endpoint, identity)
	if err == nil || ctx.Err() != nil {
		return session, ctx.Err()
	}
	env.explainUnusedDaemon(err)
	return nil, nil
}

// explainUnusedDaemon is silent when there is no daemon, the usual case.
func (env commandEnv) explainUnusedDaemon(err error) {
	switch {
	case errors.Is(err, localsocket.ErrNoListener), errors.Is(err, localsocket.ErrUnsupported):
	case errors.Is(err, modeldaemon.ErrOtherModels):
		fmt.Fprintln(env.stderr, env.language.pick("aviso: ", "warning: ")+env.staleDaemonAdvice())
	default:
		fmt.Fprintf(env.stderr, env.language.pick("aviso: daemon não usado: %v\n", "warning: daemon not used: %v\n"), err)
	}
}
