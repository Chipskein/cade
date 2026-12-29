package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

// filesPerMove bounds one transaction of ReplaceInstallationID.
const filesPerMove = 200

// ReplaceInstallationID implements storage.ComputerIndex. The id changes last:
// interrupted, the database is still a copy, and running it again goes on.
func (s *Store) ReplaceInstallationID(ctx context.Context, original string) (int, error) {
	id, err := s.InstallationID(ctx)
	if err != nil {
		return 0, err
	}
	computer := event.Computer{ID: id, Name: original}
	moved, err := s.moveFilesTo(ctx, computer)
	if err != nil {
		return moved, err
	}
	return moved, s.inTransaction(ctx, func(tx *sql.Tx) error {
		if err := moveForgottenFiles(ctx, tx, id); err != nil {
			return err
		}
		return takeNewIdentity(ctx, tx, computer)
	})
}

// moveFilesTo makes the files of this computer files of computer.
func (s *Store) moveFilesTo(ctx context.Context, computer event.Computer) (int, error) {
	files := storage.StreamOf(event.SourceFile)
	last, err := s.LastChange(ctx, files)
	if err != nil {
		return 0, err
	}
	moved := 0
	// Each file moved takes a number after last: it is not met again.
	for after := int64(0); after < last; {
		page, err := s.Changes(ctx, storage.ChangeRequest{Stream: files, After: after, Again: true, Limit: filesPerMove})
		if err != nil {
			return moved, err
		}
		count, err := s.movePage(ctx, page.Events, computer)
		if err != nil {
			return moved, err
		}
		moved, after = moved+count, page.Next
		if page.Done {
			break
		}
	}
	return moved, nil
}

func (s *Store) movePage(ctx context.Context, files []storage.SyncedEvent, computer event.Computer) (int, error) {
	moved := 0
	err := s.inTransaction(ctx, func(tx *sql.Tx) error {
		for _, file := range files {
			if file.Event.IsFromElsewhere() {
				continue
			}
			if err := moveFile(ctx, tx, file, computer); err != nil {
				return err
			}
			moved++
		}
		return nil
	})
	return moved, err
}

func moveFile(ctx context.Context, tx *sql.Tx, file storage.SyncedEvent, computer event.Computer) error {
	if err := eraseStored(ctx, tx, file.Event); err != nil {
		return err
	}
	file.Origin = storage.FileOrigin{Computer: computer, UID: file.Event.UID, Version: file.Change}
	file.Event = file.Event.OnComputer(computer)
	file.Event.UID = event.ElsewhereUID(computer.ID, file.Origin.UID)
	return syncBatch{&eventBatch{tx: tx}}.SaveSynced(ctx, file, computer.ID)
}

// moveForgottenFiles keeps the files forgotten on the computer id from coming
// back from it.
func moveForgottenFiles(ctx context.Context, tx *sql.Tx, id string) error {
	uids, err := forgottenFilesHere(ctx, tx)
	if err != nil {
		return err
	}
	for _, uid := range uids {
		there := event.ElsewhereUID(id, uid)
		_, err := tx.ExecContext(ctx, `UPDATE forget_changes SET uid = ?, computer = ? WHERE uid = ?`, there, id, uid)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE OR REPLACE forgotten_events SET uid = ? WHERE uid = ?`, there, uid)
		}
		if err != nil {
			return fmt.Errorf("move the forgotten file %q to computer %q: %w", uid, id, err)
		}
	}
	return nil
}

func forgottenFilesHere(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT uid FROM forget_changes WHERE source = ? AND computer = ''`, string(event.SourceFile))
	if err != nil {
		return nil, fmt.Errorf("list the forgotten files: %w", err)
	}
	defer rows.Close()
	var uids []string
	for rows.Next() {
		var uid string
		if err := rows.Scan(&uid); err != nil {
			return nil, fmt.Errorf("scan a forgotten file: %w", err)
		}
		uids = append(uids, uid)
	}
	return uids, rows.Err()
}

// takeNewIdentity gives this database an id no other computer has heard of,
// so what they said to have received from the old one is not about it.
func takeNewIdentity(ctx context.Context, tx *sql.Tx, original event.Computer) error {
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO sync_computers (id, name) VALUES (?, ?)`, original.ID, original.Name); err != nil {
		return fmt.Errorf("remember the computer %q: %w", original.Label(), err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sync_cursors WHERE direction = ?`, cursorAcknowledged); err != nil {
		return fmt.Errorf("drop what others received from %q: %w", original.Label(), err)
	}
	if err := unpairAll(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE store_settings SET value = `+newInstallationID+` WHERE key = ?`, installationIDSettingKey); err != nil {
		return fmt.Errorf("replace the installation id %q: %w", original.ID, err)
	}
	return nil
}

// unpairAll drops the network key, which is the original's, and with it the
// pairings made under it.
func unpairAll(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM store_settings WHERE key = ?`, string(storage.NetworkKey)); err != nil {
		return fmt.Errorf("drop the network key of the original: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sync_computers SET public_key = NULL`); err != nil {
		return fmt.Errorf("drop the pairings of the original: %w", err)
	}
	return nil
}

// ForgottenOnlyHere implements storage.ComputerIndex.
func (s *Store) ForgottenOnlyHere(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM forgotten_events WHERE uid NOT IN (SELECT uid FROM forget_changes)`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count the events forgotten only here: %w", err)
	}
	return count, nil
}
