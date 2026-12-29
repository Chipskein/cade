package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/chipskein/cade/internal/storage"
)

// runSyncStatus shows the user's other computers and what is left to do:
// `cade sync status`.
func runSyncStatus(ctx context.Context, env commandEnv, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf(env.language.pick("cade sync status não recebe argumentos, recebido %q", "cade sync status takes no arguments, got %q"), args)
	}
	return env.withSync(ctx, env.openStore, func(job syncJob) error {
		computers, err := job.side.Store.Computers(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(env.stdout, env.language.pick("este computador: %s, envia %s\n", "this computer: %s, sends %s\n"), job.side.Self.Label(), env.sentSources(job.cfg.Sync.Sources))
		for _, computer := range computers {
			fmt.Fprintf(env.stdout, "%s: %s\n", computer.Label(), env.lastSync(computer))
		}
		if len(computers) == 0 {
			fmt.Fprintln(env.stdout, env.language.pick("nenhum outro computador ainda.", "no other computer yet."))
		}
		return env.printSyncLeftovers(ctx, job)
	})
}

func (env commandEnv) sentSources(sources []string) string {
	if len(sources) == 0 {
		return env.language.pick("nada (`sync.sources` está vazio)", "nothing (`sync.sources` is empty)")
	}
	return strings.Join(sources, ", ")
}

func (env commandEnv) lastSync(computer storage.SyncedComputer) string {
	if computer.LastSyncAt.IsZero() {
		return env.language.pick("nunca sincronizado", "never synced")
	}
	return fmt.Sprintf(env.language.pick("sincronizado em %s", "synced on %s"), computer.LastSyncAt.Local().Format(statusTimeLayout))
}

var forgottenOnlyHereNoun = nounForms{
	"evento esquecido antes da primeira versão com sync, ou apagado por ingest.retention, continua nos outros computadores",
	"eventos esquecidos antes da primeira versão com sync, ou apagados por ingest.retention, continuam nos outros computadores",
	"event forgotten before the first version with sync, or erased by ingest.retention, stays on the other computers",
	"events forgotten before the first version with sync, or erased by ingest.retention, stay on the other computers"}

func (env commandEnv) printSyncLeftovers(ctx context.Context, job syncJob) error {
	missing, _, err := missingVectors(ctx, job.store)
	if err != nil {
		return err
	}
	if missing > 0 {
		fmt.Fprintln(env.stdout, env.language.count(missing, withoutVectorNoun)+env.language.pick("; calcule com `cade sync embed`", "; compute them with `cade sync embed`"))
	}
	onlyHere, err := job.side.Store.ForgottenOnlyHere(ctx)
	if err == nil && onlyHere > 0 {
		fmt.Fprintln(env.stdout, env.language.count(onlyHere, forgottenOnlyHereNoun))
	}
	return err
}
