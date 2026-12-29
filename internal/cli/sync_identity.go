package cli

import (
	"context"
	"fmt"
)

var movedFileNoun = nounForms{"arquivo passou", "arquivos passaram", "file is", "files are"}

// runSyncNewIdentity repairs a database copied from another computer:
// `cade sync new-identity desktop`, on the one that got the copy.
func runSyncNewIdentity(ctx context.Context, env commandEnv, args []string) error {
	flags := newFlagSet(syncCommand+" "+syncNewIdentityCommand, env.stderr, env.language)
	yes := yesFlag(flags, env.language.pick("confirma sem perguntar", "confirms without asking"))
	positional, err := parseCommandFlags(flags, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 || positional[0] == "" {
		return fmt.Errorf(env.language.pick("use cade sync new-identity <nome do computador de onde o banco foi copiado>, recebido %q",
			"use cade sync new-identity <name of the computer the database was copied from>, got %q"), positional)
	}
	original := positional[0]
	question := env.language.pick("Os arquivos deste banco passam a ser de %s, e os rostos achados neles são apagados aqui; o próximo `cade ingest file` lê os deste computador. Continuar? [s/N] ",
		"The files in this database become %s's, and the faces found in them are deleted here; the next `cade ingest file` reads this computer's. Go on? [y/N] ")
	confirmed, err := env.confirm(*yes, fmt.Sprintf(question, original))
	if err != nil || !confirmed {
		return err
	}
	return env.withSync(ctx, env.openStore, func(job syncJob) error {
		moved, err := job.side.Store.ReplaceInstallationID(ctx, original)
		if err != nil {
			return err
		}
		fmt.Fprintf(env.stdout, env.language.pick("identidade nova; %s a ser de %s.\n", "new identity; %s now %s's.\n"), env.language.count(moved, movedFileNoun), original)
		return nil
	})
}
