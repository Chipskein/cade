package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/syncdata"
	"github.com/chipskein/cade/internal/syncsession"
)

var (
	receivedNoun     = nounForms{"evento recebido", "eventos recebidos", "event received", "events received"}
	sentNoun         = nounForms{"enviado", "enviados", "sent", "sent"}
	alreadyHereNoun  = nounForms{"já conhecido", "já conhecidos", "already here", "already here"}
	forgottenByOther = nounForms{"esquecido", "esquecidos", "forgotten", "forgotten"}
)

func fullFlag(flags *flag.FlagSet, language Language) *bool {
	return flags.Bool("full", false, language.pick("pede tudo de novo ao outro computador, não só o que mudou", "asks the other computer for everything again, not only what changed"))
}

// warnWhatStays says when nothing of a source leaves this computer, which
// would otherwise look like a sync that lost events.
func (env commandEnv) warnWhatStays(ctx context.Context, side syncsession.Side) {
	if len(side.Sources) == 0 {
		fmt.Fprintf(env.stderr, env.language.pick("%s não envia eventos: `sync.sources` está vazio. Escolha as fontes em %s, por exemplo [\"git\", \"file\"].\n",
			"%s sends no events: `sync.sources` is empty. Choose the sources in %s, for example [\"git\", \"file\"].\n"), side.Self.Label(), env.configPath)
	}
	for _, source := range side.Sources {
		page, err := side.Store.Changes(ctx, storage.ChangeRequest{Stream: storage.StreamOf(source), Again: true, Limit: 1})
		if err == nil && len(page.Events) == 0 {
			fmt.Fprintf(env.stderr, env.language.pick("%s não tem eventos de %q, que está em `sync.sources`.\n", "%s has no events of %q, which is in `sync.sources`.\n"), side.Self.Label(), source)
		}
	}
}

// followSync shows how side's sync with the computer called other goes.
func (env commandEnv) followSync(side syncsession.Side, other string) syncsession.Side {
	status := &statusLine{out: env.stderr, interactive: env.toolkit.StderrIsTerminal}
	lastShown := env.toolkit.Now()
	side.Watch = func(progress syncsession.Progress) {
		if now := env.toolkit.Now(); now.Sub(lastShown) >= progressInterval(status.interactive) {
			lastShown = now
			status.show(env.language.pick("Sincronizando com ", "Syncing with ") + other + ": " + syncedCounts(progress, env.language))
		}
	}
	return side
}

// clearStatus erases the line followSync left on a terminal.
func (env commandEnv) clearStatus() {
	(&statusLine{out: env.stderr, visible: env.toolkit.StderrIsTerminal}).clear()
}

func (env commandEnv) printSynced(result syncsession.Result) {
	env.clearStatus()
	fmt.Fprintf(env.stdout, "%s: %s.\n", result.With.Label(), syncedCounts(result.Progress, env.language))
}

// syncedCounts is "12 eventos recebidos, 3 já conhecidos, 1 esquecido, 40 enviados".
func syncedCounts(progress syncsession.Progress, language Language) string {
	return receivedCounts(progress.Received, language) + ", " + language.count(progress.Sent, sentNoun)
}

func receivedCounts(received syncdata.Report, language Language) string {
	counts := language.count(received.Stored, receivedNoun)
	if known := received.Known; known > 0 {
		counts += ", " + language.count(known, alreadyHereNoun)
	}
	if forgotten := received.Forgotten; forgotten > 0 {
		counts += ", " + language.count(forgotten, forgottenByOther)
	}
	return counts
}

// syncError says what to do about a sync that stopped.
func (env commandEnv) syncError(ctx context.Context, err error) error {
	var newer syncsession.NewerFormatError
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, syncsession.ErrSameInstallation):
		return errors.New(env.language.pick("os dois bancos têm a mesma identidade: um é cópia do outro. No computador que recebeu a cópia, rode `cade sync new-identity <nome do original>`",
			"both databases have the same identity: one is a copy of the other. On the computer that received the copy, run `cade sync new-identity <name of the original>`"))
	case errors.Is(err, syncsession.ErrConnectionLost):
		return errors.New(env.language.pick("a conexão terminou antes do fim. O que chegou está guardado; rode de novo para continuar",
			"the connection ended before the sync did. What arrived is kept; run it again to go on"))
	case errors.As(err, &newer):
		return fmt.Errorf(env.language.pick("%s usa um cade mais novo (formato %d); atualize o cade deste computador", "%s has a newer cade (format %d); update cade on this computer"), newer.Computer.Label(), newer.Format)
	}
	return err
}
