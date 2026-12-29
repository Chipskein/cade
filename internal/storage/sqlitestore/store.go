// Package sqlitestore implements storage.EventStore on a local SQLite file
// with the sqlite-vec extension for vector search (RNF2.1).
package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	sqlitevec "github.com/asg017/sqlite-vec-go-bindings/cgo"
	_ "github.com/mattn/go-sqlite3" // registers the "sqlite3" driver

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

// DriverName is the database/sql driver that has sqlite-vec loaded. Other
// packages that read SQLite files (e.g. browser history) open it by name.
const DriverName = "sqlite3"

func init() {
	sqlitevec.Auto()
}

// Store is the SQLite-backed storage.EventStore.
type Store struct {
	db *sql.DB
}

var _ storage.EventStore = (*Store)(nil)

// Open opens (creating if needed) the database file at path and applies
// pending schema migrations.
//
//	store, err := sqlitestore.Open(ctx, "~/.local/share/cade/cade.db")
func Open(ctx context.Context, path string) (*Store, error) {
	return OpenWithHooks(ctx, path, Hooks{})
}

// OpenWithHooks is Open reporting through hooks, e.g. where a migration
// backup was written. secure_delete zeroes the old text when an event is
// deleted or replaced (an edited message), instead of leaving it in free
// pages.
func OpenWithHooks(ctx context.Context, path string, hooks Hooks) (*Store, error) {
	return OpenWithKey(ctx, path, nil, hooks)
}

// storeParams are the driver params of a read-write open.
const storeParams = "_journal_mode=WAL&_busy_timeout=5000&_foreign_keys=on&_secure_delete=on"

// OpenWithKey is OpenWithHooks on a database encrypted with key (#111):
// a new file is created encrypted, and its WAL and migration copies are
// encrypted with the same key. A key that does not match the file fails
// with ErrCipherKeyRejected, leaving the file as it was.
//
//	store, err := sqlitestore.OpenWithKey(ctx, path, key, sqlitestore.Hooks{})
func OpenWithKey(ctx context.Context, path string, key CipherKey, hooks Hooks) (*Store, error) {
	if err := restrictPermissions(path); err != nil {
		return nil, err
	}
	db, err := openKeyed(ctx, path, storeParams, key)
	if err != nil {
		return nil, err
	}
	// One connection: SQLite serialises writes anyway, and this keeps the
	// lazily created vec0 table visible to every statement.
	db.SetMaxOpenConns(1)
	if err := requireFTS5(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrate(ctx, db, path, schemaMigrations, hooks); err != nil {
		db.Close()
		return nil, fmt.Errorf("prepare database %q: %w", path, err)
	}
	return &Store{db: db}, nil
}

// Close releases the database handle.
func (s *Store) Close() error {
	return s.db.Close()
}

// SaveEvent inserts the event and its chunks atomically.
func (s *Store) SaveEvent(ctx context.Context, ev event.Event, chunks []storage.Chunk) (bool, error) {
	var inserted bool
	err := s.inTransaction(ctx, func(tx *sql.Tx) (err error) {
		inserted, err = saveEventIn(ctx, tx, ev, chunks)
		return err
	})
	return inserted, err
}

func saveEventIn(ctx context.Context, tx *sql.Tx, ev event.Event, chunks []storage.Chunk) (bool, error) {
	eventID, inserted, err := insertEventRow(ctx, tx, ev.WithoutImageText().WithoutTranscript())
	if err != nil || !inserted {
		return false, err
	}
	if err := indexPeople(ctx, tx, eventID, ev); err != nil {
		return false, err
	}
	if err := linkEntities(ctx, tx, eventID, ev); err != nil {
		return false, err
	}
	if err := linkAttachedImages(ctx, tx, eventID, ev); err != nil {
		return false, err
	}
	if err := relateEntities(ctx, tx, eventID, ev); err != nil {
		return false, err
	}
	if err := appearInEvent(ctx, tx, eventID); err != nil {
		return false, err
	}
	if err := representImage(ctx, tx, ev); err != nil {
		return false, err
	}
	if err := representTranscript(ctx, tx, ev); err != nil {
		return false, err
	}
	if err := indexEventIdentifier(ctx, tx, eventID, ev); err != nil {
		return false, err
	}
	if err := recordFileModification(ctx, tx, ev); err != nil {
		return false, err
	}
	if err := insertChunks(ctx, tx, eventID, ev, chunks); err != nil {
		return false, err
	}
	return true, nil
}

// inTransaction runs write in its own transaction, committed only if
// write succeeds.
func (s *Store) inTransaction(ctx context.Context, write func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback()
	if err := write(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

func insertEventRow(ctx context.Context, tx *sql.Tx, ev event.Event) (int64, bool, error) {
	metadata, err := encodeMetadata(ev.Metadata)
	if err != nil {
		return 0, false, err
	}
	result, err := tx.ExecContext(ctx,
		`INSERT INTO events (uid, occurred_at, source, content, metadata, content_hash) VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (uid) DO NOTHING`,
		ev.UID, toUnixMillis(ev.Timestamp), string(ev.Source), ev.Content, metadata, contentHash(ev.Content))
	if err != nil {
		return 0, false, fmt.Errorf("insert event %q: %w", ev.UID, err)
	}
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		return 0, false, err
	}
	eventID, err := result.LastInsertId()
	return eventID, err == nil, err
}

// EventsBetween returns events with from <= timestamp < to, oldest first.
func (s *Store) EventsBetween(ctx context.Context, from, to time.Time) ([]event.Event, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+eventColumns+` FROM events
		 WHERE occurred_at >= ? AND occurred_at < ?
		 ORDER BY occurred_at, id`,
		toUnixMillis(from), toUnixMillis(to))
	if err != nil {
		return nil, fmt.Errorf("query events between %s and %s: %w", from, to, err)
	}
	return collectEvents(rows)
}
