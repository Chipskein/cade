package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/dbkey"
	"github.com/chipskein/cade/internal/storage"
)

// runSyncKey shows the key of the packages, or takes the one another computer
// showed: `cade sync key`, `cade sync key --enter`.
func runSyncKey(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(syncCommand+" "+syncKeyCommand, env.stderr, env.language)
	enter := flags.Bool("enter", false, env.language.pick("digita aqui a chave mostrada no outro computador", "types here the key shown on the other computer"))
	positional, err := parseCommandFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) != 0 {
		return fmt.Errorf(env.language.pick("cade sync key não recebe argumentos, recebido %q", "cade sync key takes no arguments, got %q"), positional)
	}
	return env.withSync(ctx, env.openStore, func(job syncJob) error {
		if *enter {
			return env.enterPackageKey(ctx, job.side.Store)
		}
		return env.showPackageKey(ctx, job.side.Store)
	})
}

func (env commandEnv) enterPackageKey(ctx context.Context, secrets storage.SyncSecrets) error {
	if !env.toolkit.PassphraseTerminal.Interactive() {
		return errors.New(env.language.pick("digite a chave em um terminal", "type the key on a terminal"))
	}
	typed, err := env.toolkit.PassphraseTerminal.ReadPassphrase(env.language.pick("Chave mostrada por `cade sync key` no outro computador: ", "Key shown by `cade sync key` on the other computer: "))
	if err != nil {
		return err
	}
	key, err := dbkey.ParseRecoveryKey(string(typed))
	if err != nil {
		return err
	}
	if err := secrets.SetSyncSecret(ctx, storage.PackageKey, key); err != nil {
		return err
	}
	fmt.Fprintln(env.stdout, env.language.pick("chave guardada.", "key kept."))
	return nil
}

func (env commandEnv) showPackageKey(ctx context.Context, secrets storage.SyncSecrets) error {
	key, err := secrets.SyncSecret(ctx, storage.PackageKey)
	if err != nil {
		return err
	}
	if key == nil {
		if key, err = env.newPackageKey(ctx, secrets); err != nil {
			return err
		}
	}
	fmt.Fprintln(env.stdout, dbkey.FormatRecoveryKey(key))
	fmt.Fprintln(env.stderr, env.language.pick("Digite-a uma vez em cada computador seu, com `cade sync key --enter`. Quem a tiver lê os pacotes: não a deixe junto deles.",
		"Type it once on each computer of yours, with `cade sync key --enter`. Whoever has it reads the packages: do not leave it with them."))
	return nil
}

func (env commandEnv) newPackageKey(ctx context.Context, secrets storage.SyncSecrets) ([]byte, error) {
	key, err := dbkey.NewKey(env.toolkit.Random)
	if err != nil {
		return nil, err
	}
	return key, secrets.SetSyncSecret(ctx, storage.PackageKey, key)
}

// packageKey is the key both computers share, which only the user can take
// from one to the other.
func (env commandEnv) packageKey(ctx context.Context, secrets storage.SyncSecrets) ([]byte, error) {
	key, err := secrets.SyncSecret(ctx, storage.PackageKey)
	if err == nil && key == nil {
		return nil, errors.New(env.language.pick("falta a chave dos pacotes: crie com `cade sync key` em um computador e digite com `cade sync key --enter` no outro",
			"the package key is missing: create it with `cade sync key` on one computer and type it with `cade sync key --enter` on the other"))
	}
	return key, err
}
