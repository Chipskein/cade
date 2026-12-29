package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/ingestrun"
	"github.com/chipskein/cade/internal/localsocket"
	"github.com/chipskein/cade/internal/modeldaemon"
	"github.com/chipskein/cade/internal/pacing"
	"github.com/chipskein/cade/internal/procctl"
)

// DaemonTools let `cade daemon` keep the models loaded and `ask` use them
// (#109).
type DaemonTools struct {
	// Endpoint is where the daemon listens; nil means there is none to use.
	Endpoint localsocket.Endpoint
	Lock     ingestrun.Lock
	// LogPath receives the output of the background daemon.
	LogPath   string
	Processes procctl.Processes
	Clock     pacing.Clock
	After     modeldaemon.AfterFunc
	// Identify describes the configured models.
	Identify func(cfg config.Config) (modeldaemon.Identity, error)
	PID      int
}

// Subcommands of `cade daemon`.
const (
	daemonCommand       = "daemon"
	daemonStartCommand  = "start"
	daemonStatusCommand = "status"
	daemonStopCommand   = "stop"
	daemonRunCommand    = "run"
)

// Loading both models from a slow disk takes a minute or two; ending waits at
// most for one decode.
const (
	daemonPollInterval = 100 * time.Millisecond
	daemonLoadLimit    = 5 * time.Minute
	daemonStopLimit    = 30 * time.Second
)

func runDaemon(ctx context.Context, env commandEnv, args []string) error {
	commands := map[string]subcommand{
		daemonStartCommand:  runDaemonStart,
		daemonStatusCommand: runDaemonStatus,
		daemonStopCommand:   runDaemonStop,
		daemonRunCommand:    runDaemonHere,
	}
	if len(args) == 1 {
		if command, found := commands[args[0]]; found {
			return command(ctx, env, nil)
		}
	}
	return fmt.Errorf(env.language.pick("use cade daemon start, status, stop ou run, recebido %q", "use cade daemon start, status, stop or run, got %q"), args)
}

// runDaemonStart checks here, where the user sees the error, then starts a
// detached `cade daemon run` and waits for its models.
func runDaemonStart(ctx context.Context, env commandEnv, _ []string) error {
	cfg, err := env.loadConfig()
	if err != nil {
		return err
	}
	tools := env.toolkit.Daemon
	if _, err := tools.Identify(cfg); err != nil {
		return err
	}
	release, err := env.acquireDaemonLock()
	if err != nil {
		return err
	}
	// The child takes the lock itself; this only checked it was free.
	release()
	pid, err := tools.Processes.StartDetached(procctl.DetachedCommand{
		Args: []string{"--config", env.configPath, daemonCommand, daemonRunCommand}, LogPath: tools.LogPath})
	if err != nil {
		return err
	}
	fmt.Fprintln(env.stderr, env.language.pick("Carregando modelos…", "Loading models…"))
	if err := env.waitDaemonReady(ctx, pid); err != nil {
		return err
	}
	env.printDaemonStarted(pid, cfg.Daemon.IdleLimit())
	return nil
}

func (env commandEnv) acquireDaemonLock() (func(), error) {
	release, err := env.toolkit.Daemon.Lock.Acquire()
	if errors.Is(err, ingestrun.ErrLocked) {
		return nil, errors.New(env.language.pick("o daemon já está rodando ou carregando; veja com `cade daemon status` ou pare com `cade daemon stop`",
			"the daemon is already running or loading; see `cade daemon status` or stop it with `cade daemon stop`"))
	}
	return release, err
}

// waitDaemonReady returns once pid serves, or fails when it ends first.
func (env commandEnv) waitDaemonReady(ctx context.Context, pid int) error {
	tools := env.toolkit.Daemon
	deadline := tools.Clock.Now().Add(daemonLoadLimit)
	for tools.Clock.Now().Before(deadline) {
		_, err := modeldaemon.ReadStatus(ctx, tools.Endpoint)
		if !errors.Is(err, localsocket.ErrNoListener) {
			return err
		}
		if !tools.Processes.Alive(pid) {
			return fmt.Errorf(env.language.pick("o daemon encerrou antes de ficar pronto; veja o motivo em %s", "the daemon ended before it was ready; see why in %s"), tools.LogPath)
		}
		if err := tools.Clock.Sleep(ctx, daemonPollInterval); err != nil {
			return err
		}
	}
	return fmt.Errorf(env.language.pick("o daemon (pid %d) não ficou pronto em %v; veja %s", "the daemon (pid %d) was not ready in %v; see %s"), pid, daemonLoadLimit, tools.LogPath)
}

func (env commandEnv) printDaemonStarted(pid int, idle time.Duration) {
	fmt.Fprintf(env.stdout, env.language.pick("Daemon pronto (pid %d): o cade ask usa os modelos já carregados.\n", "Daemon ready (pid %d): cade ask uses the models already loaded.\n"), pid)
	fmt.Fprintf(env.stdout, "  %s\n", env.daemonEnding(idle))
}

// daemonEnding says when the daemon frees its memory.
func (env commandEnv) daemonEnding(idle time.Duration) string {
	if idle <= 0 {
		return env.language.pick("encerra só com: cade daemon stop", "ends only with: cade daemon stop")
	}
	return fmt.Sprintf(env.language.pick("encerra depois de %d min sem perguntas, ou com: cade daemon stop", "ends after %d min without questions, or with: cade daemon stop"),
		int(idle/time.Minute))
}

func (env commandEnv) printNoDaemon() {
	fmt.Fprintln(env.stdout, env.language.pick("Nenhum daemon rodando.", "No daemon running."))
}

func runDaemonStatus(ctx context.Context, env commandEnv, _ []string) error {
	cfg, err := env.loadConfig()
	if err != nil {
		return err
	}
	status, err := modeldaemon.ReadStatus(ctx, env.toolkit.Daemon.Endpoint)
	if errors.Is(err, localsocket.ErrNoListener) {
		env.printNoDaemon()
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintln(env.stdout, env.daemonSummary(status))
	fmt.Fprintf(env.stdout, "  %s\n", env.daemonEnding(status.IdleLimit))
	if !env.servesConfig(status, cfg) {
		fmt.Fprintf(env.stdout, "  %s\n", env.staleDaemonAdvice())
	}
	return nil
}

// daemonSummary is "rodando (pid 42) desde 2026-12-29 14:00:00, 3 perguntas".
func (env commandEnv) daemonSummary(status modeldaemon.Status) string {
	return fmt.Sprintf(env.language.pick("rodando (pid %d) desde %s, %s", "running (pid %d) since %s, %s"), status.PID,
		status.StartedAt.Format(statusTimeLayout), env.language.count(int(status.Asks), questionNoun))
}

var questionNoun = nounForms{"pergunta", "perguntas", "question", "questions"}

// servesConfig is whether an `ask` with cfg would use the daemon.
func (env commandEnv) servesConfig(status modeldaemon.Status, cfg config.Config) bool {
	identity, err := env.toolkit.Daemon.Identify(cfg)
	return err == nil && identity == status.Identity
}

func (env commandEnv) staleDaemonAdvice() string {
	return env.language.pick("os modelos, a configuração ou a versão do cade mudaram: o ask não usa este daemon; reinicie com `cade daemon stop` e `cade daemon start`",
		"the models, the configuration or cade's version changed: ask does not use this daemon; restart it with `cade daemon stop` and `cade daemon start`")
}

// runDaemonStop returns once the daemon let go of the lock, which it does
// after freeing the models.
func runDaemonStop(ctx context.Context, env commandEnv, _ []string) error {
	tools := env.toolkit.Daemon
	err := modeldaemon.RequestStop(ctx, tools.Endpoint)
	if errors.Is(err, localsocket.ErrNoListener) {
		env.printNoDaemon()
		return nil
	}
	if err != nil {
		return err
	}
	deadline := tools.Clock.Now().Add(daemonStopLimit)
	for tools.Clock.Now().Before(deadline) {
		if release, err := tools.Lock.Acquire(); err == nil {
			release()
			fmt.Fprintln(env.stdout, env.language.pick("Daemon encerrado; a memória foi liberada.", "Daemon ended; its memory is free."))
			return nil
		}
		if err := tools.Clock.Sleep(ctx, daemonPollInterval); err != nil {
			return err
		}
	}
	return fmt.Errorf(env.language.pick("o daemon não encerrou em %v", "the daemon did not end in %v"), daemonStopLimit)
}
