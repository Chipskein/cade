package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/lanlink"
	"github.com/chipskein/cade/internal/sshlink"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/syncsession"
)

// SyncTools let `cade sync` reach the user's other computers (#124).
type SyncTools struct {
	SSH sshlink.Starter
	// LAN is the local network; only `cade sync lan` opens a connection.
	LAN lanlink.Network
	// Hostname names this computer when sync.computer_name does not.
	Hostname func() (string, error)
}

// Subcommands of `cade sync`.
const (
	syncCommand            = "sync"
	syncSSHCommand         = "ssh"
	syncLANCommand         = "lan"
	syncAnswerCommand      = "answer"
	syncEmbedCommand       = "embed"
	syncStatusCommand      = "status"
	syncNewIdentityCommand = "new-identity"
	syncKeyCommand         = "key"
	syncPackCommand        = "pack"
	syncUnpackCommand      = "unpack"
)

func runSync(ctx context.Context, env commandEnv, args []string) error {
	commands := map[string]subcommand{
		syncSSHCommand:         runSyncSSH,
		syncLANCommand:         runSyncLAN,
		syncAnswerCommand:      runSyncAnswer,
		syncEmbedCommand:       runSyncEmbed,
		syncStatusCommand:      runSyncStatus,
		syncNewIdentityCommand: runSyncNewIdentity,
		syncKeyCommand:         runSyncKey,
		syncPackCommand:        runSyncPack,
		syncUnpackCommand:      runSyncUnpack,
	}
	if len(args) > 0 {
		if command, found := commands[args[0]]; found {
			return command(ctx, env, args[1:])
		}
	}
	return fmt.Errorf(env.language.pick("use cade sync ssh, lan, pack, unpack, key, status, embed ou new-identity, recebido %q; veja `cade help`", "use cade sync ssh, lan, pack, unpack, key, status, embed or new-identity, got %q; see `cade help`"), args)
}

// syncJob is the open database and what a sync needs to know of it.
type syncJob struct {
	cfg   config.Config
	store storage.EventStore
	side  syncsession.Side
}

type storeOpener func(ctx context.Context, path string) (storage.EventStore, error)

// withSync opens the database for a sync and keeps an ingestion from writing
// to it meanwhile.
func (env commandEnv) withSync(ctx context.Context, open storeOpener, use func(syncJob) error) error {
	cfg, err := env.loadConfig()
	if err != nil {
		return err
	}
	release, err := env.acquireIngestLock()
	if err != nil {
		return err
	}
	defer release()
	store, err := open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer store.Close()
	side, err := env.syncSide(ctx, cfg, store)
	if err != nil {
		return err
	}
	return use(syncJob{cfg: cfg, store: store, side: side})
}

func (env commandEnv) syncSide(ctx context.Context, cfg config.Config, store storage.EventStore) (syncsession.Side, error) {
	synced, supported := store.(storage.SyncStore)
	if !supported {
		return syncsession.Side{}, errors.New(env.language.pick("este banco não suporta sincronização", "this database does not support syncing"))
	}
	id, err := synced.InstallationID(ctx)
	if err != nil {
		return syncsession.Side{}, err
	}
	model, err := vectorModel(ctx, cfg, store)
	if err != nil {
		return syncsession.Side{}, err
	}
	return syncsession.Side{Store: synced, Self: event.Computer{ID: id, Name: env.computerName(cfg)}, Sources: cfg.Sync.EventSources(),
		EmbeddingModel: model, FaceModel: syncedFaceModel(cfg), Redact: cfg.Ingest.Redact, Now: env.toolkit.Now}, nil
}

// syncedFaceModel is the one whose faces cross; none do without sync.faces.
func syncedFaceModel(cfg config.Config) string {
	if !cfg.Sync.Faces {
		return ""
	}
	return cfg.Faces.ModelName()
}

// computerName falls back to no name, shown as the installation id: a sync
// does not depend on it.
func (env commandEnv) computerName(cfg config.Config) string {
	if cfg.Sync.ComputerName != "" {
		return cfg.Sync.ComputerName
	}
	name, err := env.toolkit.Sync.Hostname()
	if err != nil {
		env.logger.Debug("host name unknown", "error", err)
	}
	return name
}

// vectorModel is the model of the vectors stored. A new database takes the
// configured one, so vectors that arrive are not taken for another's.
func vectorModel(ctx context.Context, cfg config.Config, store storage.EventStore) (string, error) {
	index, supported := store.(storage.EmbeddingIndex)
	if !supported {
		return cfg.Embedding.ModelName(), nil
	}
	model, err := index.EmbeddingModel(ctx)
	if err != nil || model != "" {
		return model, err
	}
	return cfg.Embedding.ModelName(), index.RecordEmbeddingModel(ctx, cfg.Embedding.ModelName())
}
