package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/modeldaemon"
)

// runDaemonHere is `cade daemon run`: the daemon in this process, until it is
// stopped or idle. `start` runs it in the background.
func runDaemonHere(ctx context.Context, env commandEnv, _ []string) error {
	cfg, err := env.loadConfig()
	if err != nil {
		return err
	}
	// Read before the models load: a file replaced meanwhile must not pass
	// for the one in memory.
	identity, err := env.toolkit.Daemon.Identify(cfg)
	if err != nil {
		return err
	}
	release, err := env.acquireDaemonLock()
	if err != nil {
		return err
	}
	defer release()
	return env.serveModels(ctx, cfg, identity)
}

// serveModels loads both models before listening: until then an `ask` finds
// no daemon and loads its own.
func (env commandEnv) serveModels(ctx context.Context, cfg config.Config, identity modeldaemon.Identity) (err error) {
	embedder, err := env.toolkit.LoadEmbedder(cfg.Embedding, env.logger)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, embedder.Close()) }()
	generator, err := env.toolkit.LoadGenerator(cfg.Generation, env.logger)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, generator.Close()) }()
	tools := env.toolkit.Daemon
	listener, err := tools.Endpoint.Listen()
	if err != nil {
		return err
	}
	fmt.Fprintf(env.stdout, env.language.pick("Daemon pronto (pid %d).\n", "Daemon ready (pid %d).\n"), tools.PID)
	return modeldaemon.NewServer(modeldaemon.Options{
		Models: modeldaemon.Models{Embedder: embedder, Generator: generator}, Identity: identity, PID: tools.PID,
		IdleLimit: cfg.Daemon.IdleLimit(), After: tools.After, Now: env.toolkit.Now,
	}).Serve(ctx, listener)
}
