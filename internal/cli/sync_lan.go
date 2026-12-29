package cli

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/chipskein/cade/internal/lanlink"
	"github.com/chipskein/cade/internal/storage"
)

// Subcommands of `cade sync lan`; anything else is a computer's name.
const (
	lanPairCommand   = "pair"
	lanUnpairCommand = "unpair"
	lanListenCommand = "listen"
)

func runSyncLAN(ctx context.Context, env commandEnv, args []string) error {
	commands := map[string]subcommand{
		lanPairCommand:   runLANPair,
		lanUnpairCommand: runLANUnpair,
		lanListenCommand: runLANListen,
	}
	if len(args) > 0 {
		if command, found := commands[args[0]]; found {
			return command(ctx, env, args[1:])
		}
	}
	return runLANSync(ctx, env, args)
}

// runLANSync syncs with a paired computer that is listening:
// `cade sync lan notebook`.
func runLANSync(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(syncCommand+" "+syncLANCommand, env.stderr, env.language)
	at := flags.String("at", "", env.language.pick("endereço do outro computador, se mudou", "the other computer's address, if it changed"))
	full := fullFlag(flags, env.language)
	positional, err := parseCommandFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 || positional[0] == "" {
		return fmt.Errorf(env.language.pick("use cade sync lan <nome>, pair, unpair ou listen, recebido %q", "use cade sync lan <name>, pair, unpair or listen, got %q"), positional)
	}
	return env.withSync(ctx, env.openStore, func(job syncJob) error {
		job.side.Full = *full
		computer, address, err := env.placeOf(ctx, job, positional[0], *at)
		if err != nil {
			return err
		}
		return env.syncOverLAN(ctx, job, computer, address)
	})
}

// placeOf finds the paired computer called name and where to call it.
func (env commandEnv) placeOf(ctx context.Context, job syncJob, name, at string) (storage.SyncedComputer, netip.AddrPort, error) {
	computer, err := env.pairedComputer(ctx, job.side.Store, name)
	if err != nil {
		return computer, netip.AddrPort{}, err
	}
	if at != "" {
		computer.Address = at
	}
	address, err := lanlink.ParseAddress(computer.Address)
	return computer, address, err
}

func (env commandEnv) pairedComputer(ctx context.Context, index storage.ComputerIndex, name string) (storage.SyncedComputer, error) {
	found, err := env.knownComputer(ctx, index, name)
	if err != nil {
		return storage.SyncedComputer{}, err
	}
	computers, err := index.Computers(ctx)
	if err != nil {
		return storage.SyncedComputer{}, err
	}
	for _, computer := range computers {
		if computer.ID == found.ID && len(computer.PublicKey) > 0 {
			return computer, nil
		}
	}
	return storage.SyncedComputer{}, fmt.Errorf(env.language.pick("%s não está pareado; rode `cade sync lan pair` nos dois computadores", "%s is not paired; run `cade sync lan pair` on both computers"), name)
}

func (env commandEnv) syncOverLAN(ctx context.Context, job syncJob, computer storage.SyncedComputer, address netip.AddrPort) error {
	link, err := env.lanLink(ctx, job.side.Store)
	if err != nil {
		return err
	}
	env.warnWhatStays(ctx, job.side)
	conn, err := link.Call(ctx, address, computer.PublicKey)
	if err != nil {
		return env.lanError(ctx, err, computer.Label())
	}
	side := env.followSync(job.side, computer.Label())
	side.Expected = computer.ID
	result, err := side.Call(ctx, conn)
	closeErr := conn.Close()
	if err != nil {
		return env.syncError(ctx, err)
	}
	if closeErr != nil {
		env.logger.Debug("close the connection after the sync", "error", closeErr)
	}
	// It answered there: the next sync needs no --at.
	computer.Address, computer.Name = address.String(), result.With.Name
	if err := job.side.Store.PairComputer(ctx, computer); err != nil {
		return err
	}
	env.printSynced(result)
	return env.embedReceived(ctx, job)
}

// lanLink is this computer on the local network, with the key it is known by.
func (env commandEnv) lanLink(ctx context.Context, secrets storage.SyncSecrets) (lanlink.Link, error) {
	seed, err := secrets.SyncSecret(ctx, storage.NetworkKey)
	if err != nil {
		return lanlink.Link{}, err
	}
	if seed == nil {
		if seed, err = env.newNetworkKey(ctx, secrets); err != nil {
			return lanlink.Link{}, err
		}
	}
	identity, err := lanlink.NewIdentity(seed)
	return lanlink.Link{Network: env.toolkit.Sync.LAN, Identity: identity}, err
}
