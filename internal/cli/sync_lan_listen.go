package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/lanlink"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/syncsession"
)

func portFlag(flags *flag.FlagSet, language Language) *int {
	return flags.Int("port", lanlink.DefaultPort, language.pick("porta onde atender", "port to answer on"))
}

// runLANListen answers the paired computers until Ctrl-C:
// `cade sync lan listen`.
func runLANListen(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(strings.Join([]string{syncCommand, syncLANCommand, lanListenCommand}, " "), env.stderr, env.language)
	port := portFlag(flags, env.language)
	positional, err := parseCommandFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) != 0 {
		return fmt.Errorf(env.language.pick("cade sync lan listen não recebe argumentos, recebido %q", "cade sync lan listen takes no arguments, got %q"), positional)
	}
	// Only a sync under way keeps ingestions out, not the wait for one.
	return env.withStore(ctx, func(cfg config.Config, store storage.EventStore) error {
		side, err := env.syncSide(ctx, cfg, store)
		if err != nil {
			return err
		}
		return env.listenOnLAN(ctx, syncJob{cfg: cfg, store: store, side: side}, *port)
	})
}

func (env commandEnv) listenOnLAN(ctx context.Context, job syncJob, port int) error {
	link, err := env.lanLink(ctx, job.side.Store)
	if err != nil {
		return err
	}
	listener, err := link.Listen(ctx, port)
	if err != nil {
		return err
	}
	defer listener.Close()
	places, err := listener.Places()
	if err != nil {
		return err
	}
	env.warnWhatStays(ctx, job.side)
	fmt.Fprintf(env.stdout, env.language.pick("Atendendo os computadores pareados em %s; Ctrl-C encerra.\n", "Answering the paired computers on %s; Ctrl-C ends.\n"), strings.Join(places, ", "))
	for {
		err := env.answerNext(ctx, job, listener)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// answerNext serves one computer. What goes wrong with it is reported, and the
// next one is still served.
func (env commandEnv) answerNext(ctx context.Context, job syncJob, listener *lanlink.Listener) error {
	var caller storage.SyncedComputer
	conn, err := listener.Accept(ctx, func(public []byte) bool {
		var paired bool
		caller, paired = env.computerWithKey(ctx, job.side.Store, public)
		return paired
	})
	if env.reportRefusal(err) {
		return nil
	}
	if err != nil {
		return env.lanError(ctx, err, "")
	}
	defer conn.Close()
	if err := env.answerOnLAN(ctx, job, caller, conn); err != nil {
		fmt.Fprintf(env.stderr, "%s: %v\n", caller.Label(), err)
	}
	return nil
}

// computerWithKey reads the pairings at each call, so one undone meanwhile no
// longer lets in.
func (env commandEnv) computerWithKey(ctx context.Context, index storage.ComputerIndex, public []byte) (storage.SyncedComputer, bool) {
	computers, err := index.Computers(ctx)
	if err != nil {
		env.logger.Warn("read the paired computers", "error", err)
	}
	for _, computer := range computers {
		if len(computer.PublicKey) > 0 && string(computer.PublicKey) == string(public) {
			return computer, true
		}
	}
	return storage.SyncedComputer{}, false
}

func (env commandEnv) answerOnLAN(ctx context.Context, job syncJob, caller storage.SyncedComputer, conn *lanlink.Conn) error {
	release, err := env.acquireIngestLock()
	if err != nil {
		return errors.Join(err, syncsession.Refuse(conn, err.Error()), conn.LastWord())
	}
	defer release()
	side := env.followSync(job.side, caller.Label())
	side.Expected = caller.ID
	result, err := side.Answer(ctx, conn)
	if err != nil {
		return env.syncError(ctx, err)
	}
	// The caller need not wait for the vectors computed here.
	if err := conn.Close(); err != nil {
		env.logger.Debug("close the connection after the sync", "error", err)
	}
	env.printSynced(result)
	return env.embedReceived(ctx, job)
}
