package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
)

// What `cade sync` needs to find what another computer lacks (#124). Every
// write to an event, and every event the user forgets, takes the next number
// of a sequence that never goes back (AUTOINCREMENT: the number of a deleted
// row is not given again), so "what changed after N" is one query and the
// other computer only has to remember N.
var createSyncTables = []string{`
CREATE TABLE IF NOT EXISTS sync_computers (
	id           TEXT PRIMARY KEY,           -- its installation id
	name         TEXT    NOT NULL,
	address      TEXT    NOT NULL DEFAULT '', -- where it answers on the local network
	public_key   BLOB,                        -- set once paired on the local network
	last_sync_at INTEGER NOT NULL DEFAULT 0   -- unix milliseconds, UTC
)`, `
CREATE TABLE IF NOT EXISTS sync_cursors (
	computer  TEXT    NOT NULL,
	stream    TEXT    NOT NULL, -- storage.ChangeStream
	direction TEXT    NOT NULL, -- cursorReceived or cursorAcknowledged
	seq       INTEGER NOT NULL,
	PRIMARY KEY (computer, stream, direction)
)`, `
CREATE TABLE IF NOT EXISTS event_changes (
	seq           INTEGER PRIMARY KEY AUTOINCREMENT,
	event_id      INTEGER NOT NULL UNIQUE REFERENCES events(id) ON DELETE CASCADE,
	received_from TEXT    NOT NULL DEFAULT '', -- the computer it came from, which already has it
	received_seq  INTEGER NOT NULL DEFAULT 0   -- its number there
)`, `
CREATE TABLE IF NOT EXISTS forget_changes (
	seq           INTEGER PRIMARY KEY AUTOINCREMENT,
	uid           TEXT    NOT NULL UNIQUE, -- as in forgotten_events
	source        TEXT    NOT NULL,
	computer      TEXT    NOT NULL, -- where a file is; empty means here
	origin_uid    TEXT    NOT NULL, -- its UID there
	received_from TEXT    NOT NULL DEFAULT ''
)`, `
CREATE TABLE IF NOT EXISTS files_elsewhere (
	event_id   INTEGER PRIMARY KEY REFERENCES events(id) ON DELETE CASCADE,
	computer   TEXT    NOT NULL,
	origin_uid TEXT    NOT NULL, -- the event's UID on its computer
	version    INTEGER NOT NULL  -- its change number there: the newer one wins
)`}

// loggedEventColumns are the ones another computer receives; the others are
// derived, and indexing an event writes them again.
const loggedEventColumns = `uid, occurred_at, source, content, metadata`

// createSyncTriggers number the writes in SQL, so that none is left out,
// whichever code makes it. They delete before inserting because the conflict
// clause of the statement that fires a trigger replaces the trigger's own.
var createSyncTriggers = []string{
	`CREATE TRIGGER IF NOT EXISTS event_added AFTER INSERT ON events BEGIN
	INSERT INTO event_changes (event_id) VALUES (NEW.id);
END`,
	`CREATE TRIGGER IF NOT EXISTS event_changed AFTER UPDATE OF ` + loggedEventColumns + ` ON events BEGIN
	DELETE FROM event_changes WHERE event_id = NEW.id;
	INSERT INTO event_changes (event_id) VALUES (NEW.id);
END`}

// createFileModificationsByComputer replaces the table of schema version 4,
// which two computers with the same path would share.
const createFileModificationsByComputer = `
CREATE TABLE file_modifications (
	computer    TEXT    NOT NULL DEFAULT '', -- where the file is; empty means here
	path        TEXT    NOT NULL,
	modified_at INTEGER NOT NULL, -- unix milliseconds, UTC
	size        INTEGER NOT NULL,
	PRIMARY KEY (computer, path, modified_at)
)`

// installationIDSettingKey names this database among the user's computers. It
// is random: a hostname can change, repeat, or name its owner.
const installationIDSettingKey = "sync_installation_id"

const newInstallationID = `lower(hex(randomblob(16)))`

// syncSchemaVersion is the first with the tables above.
const syncSchemaVersion = 23

// createSync is schema version 23. The events already stored are numbered in
// the order they were stored, so the first sync sends them all.
func createSync(ctx context.Context, tx *sql.Tx) error {
	statements := append([]string{}, createSyncTables...)
	statements = append(statements, createSyncTriggers...)
	statements = append(statements,
		`INSERT OR IGNORE INTO event_changes (event_id) SELECT id FROM events ORDER BY id`,
		`INSERT OR IGNORE INTO store_settings (key, value) VALUES ('`+installationIDSettingKey+`', `+newInstallationID+`)`)
	if err := executeAll(ctx, tx, statements); err != nil {
		return fmt.Errorf("create the tables of sync: %w", err)
	}
	return separateEditsByComputer(ctx, tx)
}

// separateEditsByComputer rebuilds file_modifications, since SQLite cannot
// change a primary key in place.
func separateEditsByComputer(ctx context.Context, tx *sql.Tx) error {
	var separated bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info('file_modifications') WHERE name = 'computer')`).Scan(&separated)
	if err != nil {
		return fmt.Errorf("read the columns of file_modifications: %w", err)
	}
	if separated {
		return nil
	}
	err = executeAll(ctx, tx, []string{
		`ALTER TABLE file_modifications RENAME TO file_modifications_by_path`,
		createFileModificationsByComputer,
		`INSERT INTO file_modifications (path, modified_at, size) SELECT path, modified_at, size FROM file_modifications_by_path`,
		`DROP TABLE file_modifications_by_path`})
	if err != nil {
		return fmt.Errorf("separate file edits by computer: %w", err)
	}
	return nil
}

func executeAll(ctx context.Context, tx *sql.Tx, statements []string) error {
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
