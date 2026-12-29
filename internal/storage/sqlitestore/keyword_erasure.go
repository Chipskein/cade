package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
)

// keywordIndexes are the FTS5 tables. Deleting a row from a contentless one
// only writes a tombstone: the row's words, with their positions, stay in the
// index's own blocks until its segments are merged, out of reach of
// secure_delete and VACUUM. FTS5's 'secure-delete' option would remove them at
// once, but it refuses contentless_delete tables, and so does 'rebuild'.
var keywordIndexes = []string{"chunks_fts", "event_identifiers_fts"}

// firstTombstoneID is the lowest id of a tombstone page in an index's _data
// table: FTS5 numbers segments up to 65,535 from bit 37 of the id, and adds
// 65,536 to the segment for its tombstones (FTS5_TOMBSTONE_ROWID).
const firstTombstoneID = int64(1<<16) << 37

// statementRunner is satisfied by both *sql.DB and *sql.Tx.
type statementRunner interface {
	queryRower
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// eraseDeletedWords merges each keyword index into one segment, which leaves
// out the words of deleted rows; secure_delete zeroes the old segments. An
// index already merged costs nothing.
func eraseDeletedWords(ctx context.Context, runner statementRunner) error {
	for _, index := range keywordIndexes {
		if err := mergeKeywordIndex(ctx, runner, index); err != nil {
			return err
		}
	}
	return nil
}

// mergeKeywordIndex skips an index that does not exist: a database migrated
// only up to an older version has yet to create it.
func mergeKeywordIndex(ctx context.Context, runner statementRunner, index string) error {
	var exists bool
	if err := runner.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name = ?)`, index).Scan(&exists); err != nil {
		return fmt.Errorf("look up keyword index %s: %w", index, err)
	}
	if !exists {
		return nil
	}
	if _, err := runner.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %[1]s (%[1]s) VALUES ('optimize')`, index)); err != nil {
		return fmt.Errorf("erase deleted words from %s: %w", index, err)
	}
	return nil
}

// EraseReplacedWords implements storage.EventStore. It merges only an index
// with deleted rows: every ingestion ends here, and a merge rewrites the
// whole index (1.6 s for 295,000 chunks).
//
//	err := store.EraseReplacedWords(ctx) // after UpdateEvent replaced a text
func (s *Store) EraseReplacedWords(ctx context.Context) error {
	for _, index := range keywordIndexes {
		deleted, err := hasDeletedRows(ctx, s.db, index)
		if err != nil {
			return err
		}
		if !deleted {
			continue
		}
		if err := mergeKeywordIndex(ctx, s.db, index); err != nil {
			return err
		}
	}
	return nil
}

func hasDeletedRows(ctx context.Context, querier queryRower, index string) (bool, error) {
	var deleted bool
	err := querier.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+index+`_data WHERE id >= ?)`, firstTombstoneID).Scan(&deleted)
	if err != nil {
		return false, fmt.Errorf("look for deleted rows in %s: %w", index, err)
	}
	return deleted, nil
}

// eraseWordsForgottenBefore (schema version 21) erases what forget, edits and
// retention left in the keyword indexes until then. Derived data only: no
// backup, which would keep a copy of those words.
func eraseWordsForgottenBefore(ctx context.Context, tx *sql.Tx) error {
	return eraseDeletedWords(ctx, tx)
}
