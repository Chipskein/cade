package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/sshlink"
)

// runSyncSSH syncs with the cade of another computer, both ways:
// `cade sync ssh notebook`.
func runSyncSSH(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(syncCommand+" "+syncSSHCommand, env.stderr, env.language)
	command := flags.String("remote-command", "", env.language.pick("como chamar o cade no outro computador (padrão: cade)", "how to call cade on the other computer (default: cade)"))
	full := fullFlag(flags, env.language)
	positional, err := parseCommandFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 {
		return fmt.Errorf(env.language.pick("use cade sync ssh <destino>, recebido %q", "use cade sync ssh <destination>, got %q"), positional)
	}
	target := sshlink.Target{Destination: positional[0], Command: *command}
	return env.withSync(ctx, env.openStore, func(job syncJob) error {
		job.side.Full = *full
		return env.syncThroughSSH(ctx, job, target)
	})
}

func (env commandEnv) syncThroughSSH(ctx context.Context, job syncJob, target sshlink.Target) error {
	env.warnWhatStays(ctx, job.side)
	process, err := sshlink.Dial(ctx, env.toolkit.Sync.SSH, target, env.askRemoteKey(target))
	if err != nil {
		return env.sshError(ctx, err, target)
	}
	result, err := env.followSync(job.side, target.Destination).Call(ctx, process)
	closeErr := process.Close()
	if err != nil {
		return env.syncError(ctx, err)
	}
	env.printSynced(result)
	if closeErr != nil {
		return env.sshError(ctx, closeErr, target)
	}
	return env.embedReceived(ctx, job)
}

// askRemoteKey asks here for the key of the other computer's database: over
// ssh its vault may be locked, and it has no terminal to ask on.
func (env commandEnv) askRemoteKey(target sshlink.Target) func() (string, error) {
	return func() (string, error) {
		prompt := env.language.pick("O banco em %s está cifrado e a chave não pôde ser lida lá.\nChave de recuperação (ou frase-senha): ",
			"The database on %s is encrypted and its key could not be read there.\nRecovery key (or passphrase): ")
		key, err := env.toolkit.PassphraseTerminal.ReadPassphrase(fmt.Sprintf(prompt, target.Destination))
		return string(key), err
	}
}

// sshError says what to do about how ssh ended.
func (env commandEnv) sshError(ctx context.Context, err error, target sshlink.Target) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var exit sshlink.ExitError
	if !errors.As(err, &exit) {
		return err
	}
	switch {
	case exit.CommandNotFound():
		return fmt.Errorf(env.language.pick("%s não achou o cade: o PATH de uma sessão SSH é mais curto que o do terminal. Diga onde ele está: cade sync ssh %s --remote-command '~/.local/bin/cade'",
			"%s did not find cade: the PATH of an SSH session is shorter than the terminal's. Say where it is: cade sync ssh %s --remote-command '~/.local/bin/cade'"), target.Destination, target.Destination)
	case exit.NoConnection():
		return fmt.Errorf(env.language.pick("o ssh não conectou a %s; confira com `ssh %s`", "ssh did not connect to %s; check with `ssh %s`"), target.Destination, target.Destination)
	}
	return fmt.Errorf(env.language.pick("o cade em %s terminou com código %d; o motivo está acima", "the cade on %s ended with code %d; the reason is above"), target.Destination, exit.Code)
}
