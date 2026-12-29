package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strings"

	"github.com/chipskein/cade/internal/lanlink"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/syncsession"
)

func (env commandEnv) newNetworkKey(ctx context.Context, secrets storage.SyncSecrets) ([]byte, error) {
	seed := make([]byte, lanlink.SeedSize)
	if _, err := io.ReadFull(env.toolkit.Random, seed); err != nil {
		return nil, fmt.Errorf("draw the network key: %w", err)
	}
	return seed, secrets.SetSyncSecret(ctx, storage.NetworkKey, seed)
}

// runLANPair makes two computers know each other's keys: `cade sync lan pair`
// on one shows an address and a code, `cade sync lan pair ADDRESS` on the other
// asks for it.
func runLANPair(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(strings.Join([]string{syncCommand, syncLANCommand, lanPairCommand}, " "), env.stderr, env.language)
	port := portFlag(flags, env.language)
	positional, err := parseCommandFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) > 1 {
		return fmt.Errorf(env.language.pick("use cade sync lan pair [endereço], recebido %q", "use cade sync lan pair [address], got %q"), positional)
	}
	return env.withSync(ctx, env.openStore, func(job syncJob) error {
		link, err := env.lanLink(ctx, job.side.Store)
		if err != nil {
			return err
		}
		if len(positional) == 1 {
			return env.pairWith(ctx, job.side, link, positional[0])
		}
		return env.waitToPair(ctx, job.side, link, *port)
	})
}

func (env commandEnv) pairWith(ctx context.Context, side syncsession.Side, link lanlink.Link, place string) error {
	address, err := lanlink.ParseAddress(place)
	if err != nil {
		return err
	}
	if !env.toolkit.PassphraseTerminal.Interactive() {
		return errors.New(env.language.pick("digite o código em um terminal", "type the code on a terminal"))
	}
	typed, err := env.toolkit.PassphraseTerminal.ReadPassphrase(env.language.pick("Código mostrado no outro computador: ", "Code shown on the other computer: "))
	if err != nil {
		return err
	}
	code, err := lanlink.ParseCode(string(typed))
	if err != nil {
		return err
	}
	peer, err := link.Pair(ctx, address, code, side.Self)
	if err != nil {
		return env.lanError(ctx, err, address.String())
	}
	return env.keepPeer(ctx, side, peer, address)
}

// waitToPair shows the code and waits: one try after another, since a wrong
// code may be a typo, until the time ends.
func (env commandEnv) waitToPair(ctx context.Context, side syncsession.Side, link lanlink.Link, port int) error {
	waiting, stop := context.WithTimeout(ctx, lanlink.PairingLimit)
	defer stop()
	listener, err := link.Listen(waiting, port)
	if err != nil {
		return err
	}
	defer listener.Close()
	code, err := lanlink.NewCode(env.toolkit.Random)
	if err != nil {
		return err
	}
	if err := env.showCode(listener, code); err != nil {
		return err
	}
	for {
		peer, err := listener.AwaitPair(waiting, code, side.Self)
		if err == nil {
			return env.keepPeer(ctx, side, peer, netip.AddrPortFrom(peer.Address, lanlink.DefaultPort))
		}
		if !env.reportRefusal(err) {
			return env.pairingEnded(ctx, err)
		}
	}
}

func (env commandEnv) showCode(listener *lanlink.Listener, code lanlink.Code) error {
	places, err := listener.Places()
	if err != nil {
		return err
	}
	fmt.Fprintf(env.stdout, env.language.pick("Código: %s (vale por %d minutos)\nNo outro computador, rode um destes e digite o código:\n",
		"Code: %s (good for %d minutes)\nOn the other computer, run one of these and type the code:\n"), code, int(lanlink.PairingLimit.Minutes()))
	for _, place := range places {
		fmt.Fprintf(env.stdout, "  cade sync lan pair %s\n", place)
	}
	return nil
}

// reportRefusal says who was not let in; false means the wait itself ended.
func (env commandEnv) reportRefusal(err error) bool {
	var refused lanlink.RefusedError
	if !errors.As(err, &refused) {
		return false
	}
	reason := env.language.pick("não respondeu como um cade", "did not answer as a cade does")
	switch {
	case errors.Is(err, lanlink.ErrWrongCode):
		reason = env.language.pick("código errado", "wrong code")
	case errors.Is(err, lanlink.ErrNotPaired):
		reason = env.language.pick("não está pareado", "not paired")
	case errors.Is(err, lanlink.ErrPublicAddress):
		reason = env.language.pick("vem de fora da rede local", "comes from outside the local network")
	}
	fmt.Fprintf(env.stderr, env.language.pick("recusado %s: %s\n", "refused %s: %s\n"), refused.From, reason)
	return true
}

func (env commandEnv) pairingEnded(ctx context.Context, err error) error {
	if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		return errors.New(env.language.pick("o código expirou sem ninguém usá-lo; rode `cade sync lan pair` de novo", "the code expired unused; run `cade sync lan pair` again"))
	}
	return env.lanError(ctx, err, "")
}

func (env commandEnv) keepPeer(ctx context.Context, side syncsession.Side, peer lanlink.Peer, address netip.AddrPort) error {
	if peer.ID == side.Self.ID {
		return env.syncError(ctx, syncsession.ErrSameInstallation)
	}
	place := netip.AddrPortFrom(address.Addr(), lanlink.DefaultPort).String()
	if err := side.Store.PairComputer(ctx, storage.SyncedComputer{Computer: peer.Computer, Address: place, PublicKey: peer.PublicKey}); err != nil {
		return err
	}
	fmt.Fprintf(env.stdout, env.language.pick("pareado com %s. Para sincronizar: `cade sync lan listen` em um e `cade sync lan <nome>` no outro.\n",
		"paired with %s. To sync: `cade sync lan listen` on one and `cade sync lan <name>` on the other.\n"), peer.Label())
	return nil
}

// runLANUnpair stops letting a computer in, such as one lost or sold:
// `cade sync lan unpair notebook`.
func runLANUnpair(ctx context.Context, env commandEnv, args []string) error {
	if len(args) != 1 || args[0] == "" {
		return fmt.Errorf(env.language.pick("use cade sync lan unpair <nome>, recebido %q", "use cade sync lan unpair <name>, got %q"), args)
	}
	return env.withSync(ctx, env.openStore, func(job syncJob) error {
		computer, err := env.pairedComputer(ctx, job.side.Store, args[0])
		if err != nil {
			return err
		}
		computer.PublicKey = nil
		if err := job.side.Store.PairComputer(ctx, computer); err != nil {
			return err
		}
		fmt.Fprintf(env.stdout, env.language.pick("%s não entra mais pela rede local. O que ele já recebeu continua lá.\n", "%s is not let in on the local network any more. What it already received stays there.\n"), computer.Label())
		return nil
	})
}

// lanError says what to do about a connection that was not made.
func (env commandEnv) lanError(ctx context.Context, err error, other string) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, lanlink.ErrWrongCode):
		return errors.New(env.language.pick("os códigos não batem; confira o que está na tela do outro computador", "the codes differ; check what the other computer shows"))
	case errors.Is(err, lanlink.ErrNotPaired):
		return fmt.Errorf(env.language.pick("quem respondeu não é o %s pareado, ou não conhece este computador; pareie de novo com `cade sync lan pair`",
			"who answered is not the paired %s, or does not know this computer; pair again with `cade sync lan pair`"), other)
	case errors.Is(err, lanlink.ErrPublicAddress):
		return err
	}
	return fmt.Errorf(env.language.pick("%w\nConfira se o outro computador está com `cade sync lan listen` aberto, se o firewall dele libera a porta e, se o endereço mudou, use --at",
		"%w\nCheck that the other computer has `cade sync lan listen` open, that its firewall allows the port and, if the address changed, use --at"), err)
}
