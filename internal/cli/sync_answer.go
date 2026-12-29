package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/chipskein/cade/internal/dbkey"
	"github.com/chipskein/cade/internal/sshlink"
	"github.com/chipskein/cade/internal/storage"
)

// standardStreams is the connection of a process that answers a sync.
type standardStreams struct {
	io.Reader
	io.Writer
}

// runSyncAnswer answers a sync on stdin and stdout, for the ssh of another
// computer to run. Nothing else may be written to stdout.
func runSyncAnswer(ctx context.Context, env commandEnv, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf(env.language.pick("cade sync answer não recebe argumentos, recebido %q", "cade sync answer takes no arguments, got %q"), args)
	}
	connection := standardStreams{env.toolkit.Stdin, env.stdout}
	missing := 0
	err := env.withSync(ctx, env.openAnswering(connection), func(job syncJob) error {
		env.warnWhatStays(ctx, job.side)
		if err := sshlink.SayReady(connection); err != nil {
			return err
		}
		if _, err := job.side.Answer(ctx, connection); err != nil {
			return env.syncError(ctx, err)
		}
		var err error
		missing, _, err = missingVectors(ctx, job.store)
		return err
	})
	if err != nil || missing == 0 {
		return err
	}
	return env.embedInBackground()
}

// openAnswering opens the database, asking the caller for its key when it
// cannot be read here.
func (env commandEnv) openAnswering(connection io.ReadWriter) storeOpener {
	return func(ctx context.Context, path string) (storage.EventStore, error) {
		if _, _, err := env.databaseKey(ctx, path); err == nil {
			return env.openStore(ctx, path)
		}
		typed, err := sshlink.AskRecoveryKey(connection)
		if err != nil {
			return nil, err
		}
		return env.toolkit.OpenStore(ctx, path, typedDatabaseKey(typed), env.reportBackup)
	}
}

// typedDatabaseKey reads a recovery key or, where the database has one, a
// passphrase; opening the database tells whether it is right.
func typedDatabaseKey(typed string) []byte {
	key, err := dbkey.ParseRecoveryKey(typed)
	if err != nil {
		return []byte(typed)
	}
	return key
}
