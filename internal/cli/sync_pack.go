package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/syncpackage"
	"github.com/chipskein/cade/internal/syncsession"
)

// runSyncPack writes an encrypted file for a computer out of reach:
// `cade sync pack /media/usb/desktop.cade --to notebook`.
func runSyncPack(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(syncCommand+" "+syncPackCommand, env.stderr, env.language)
	to := flags.String("to", "", env.language.pick("só o que falta neste computador (veja `cade sync status`)", "only what this computer lacks (see `cade sync status`)"))
	positional, err := parseCommandFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 {
		return fmt.Errorf(env.language.pick("use cade sync pack <arquivo>, recebido %q", "use cade sync pack <file>, got %q"), positional)
	}
	path := config.ExpandHome(positional[0])
	return env.withSync(ctx, env.openStore, func(job syncJob) error { return env.pack(ctx, job, path, *to) })
}

func (env commandEnv) pack(ctx context.Context, job syncJob, path, to string) error {
	key, err := env.packageKey(ctx, job.side.Store)
	if err != nil {
		return err
	}
	receiver, err := env.knownComputer(ctx, job.side.Store, to)
	if err != nil {
		return err
	}
	env.warnWhatStays(ctx, job.side)
	sent := 0
	err = syncpackage.WriteFile(path, key, env.toolkit.Random, func(out io.Writer) error {
		sent, err = env.followSync(job.side, path).Pack(ctx, out, receiver)
		return err
	})
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf(env.language.pick("%q já existe; escolha outro nome ou apague-o antes", "%q already exists; choose another name or delete it first"), path)
	}
	if err != nil {
		return err
	}
	env.clearStatus()
	fmt.Fprintf(env.stdout, env.language.pick("%s: %s. No outro computador: cade sync unpack <arquivo>\n", "%s: %s. On the other computer: cade sync unpack <file>\n"), path, env.language.count(sent, eventNoun))
	return nil
}

// knownComputer finds the computer the user calls name; the zero one is any.
func (env commandEnv) knownComputer(ctx context.Context, index storage.ComputerIndex, name string) (event.Computer, error) {
	if name == "" {
		return event.Computer{}, nil
	}
	computers, err := index.Computers(ctx)
	if err != nil {
		return event.Computer{}, err
	}
	var matches []event.Computer
	var known []string
	for _, computer := range computers {
		known = append(known, computer.Label())
		if strings.EqualFold(computer.Name, name) || computer.ID == name {
			matches = append(matches, computer.Computer)
		}
	}
	if len(matches) != 1 {
		return event.Computer{}, fmt.Errorf(env.language.pick("%d computadores chamados %q; conhecidos: %q", "%d computers called %q; known: %q"), len(matches), name, known)
	}
	return matches[0], nil
}

// runSyncUnpack stores what `cade sync pack` wrote on another computer.
func runSyncUnpack(ctx context.Context, env commandEnv, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf(env.language.pick("use cade sync unpack <arquivo>, recebido %q", "use cade sync unpack <file>, got %q"), args)
	}
	path := config.ExpandHome(args[0])
	return env.withSync(ctx, env.openStore, func(job syncJob) error {
		result, err := env.unpack(ctx, job, path)
		if err != nil {
			return env.packageError(ctx, err)
		}
		env.clearStatus()
		fmt.Fprintf(env.stdout, "%s: %s.\n", result.With.Label(), receivedCounts(result.Received, env.language))
		return env.embedReceived(ctx, job)
	})
}

func (env commandEnv) unpack(ctx context.Context, job syncJob, path string) (syncsession.Result, error) {
	key, err := env.packageKey(ctx, job.side.Store)
	if err != nil {
		return syncsession.Result{}, err
	}
	var result syncsession.Result
	err = syncpackage.ReadFile(path, key, func(in io.Reader) error {
		result, err = env.followSync(job.side, path).Unpack(ctx, in)
		return err
	})
	return result, err
}

// packageError says what to do about a package that was not read.
func (env commandEnv) packageError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, syncpackage.ErrNotAPackage):
		return errors.New(env.language.pick("o arquivo não é um pacote do cade sync", "the file is not a cade sync package"))
	case errors.Is(err, syncpackage.ErrWrongKey):
		return errors.New(env.language.pick("o pacote foi feito com outra chave; digite a do outro computador com `cade sync key --enter`", "the package was made with another key; type the other computer's with `cade sync key --enter`"))
	case errors.Is(err, syncpackage.ErrDamaged):
		return errors.New(env.language.pick("o pacote está danificado ou incompleto; nada foi guardado. Copie-o ou gere-o de novo", "the package is damaged or incomplete; nothing was stored. Copy it or make it again"))
	case errors.Is(err, syncsession.ErrSameInstallation):
		return errors.New(env.language.pick("o pacote foi feito neste computador, ou num cujo banco é cópia deste; nesse caso, rode `cade sync new-identity <nome do original>` no que recebeu a cópia",
			"the package was made on this computer, or on one whose database is a copy of this; in that case, run `cade sync new-identity <name of the original>` on the one that got the copy"))
	}
	return env.syncError(ctx, err)
}
