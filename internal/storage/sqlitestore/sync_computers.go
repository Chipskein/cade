package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.SyncStore = (*Store)(nil)

// Computers implements storage.ComputerIndex.
func (s *Store) Computers(ctx context.Context) ([]storage.SyncedComputer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, address, public_key, last_sync_at FROM sync_computers ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("list the other computers: %w", err)
	}
	defer rows.Close()
	var computers []storage.SyncedComputer
	for rows.Next() {
		var computer storage.SyncedComputer
		var millis int64
		if err := rows.Scan(&computer.ID, &computer.Name, &computer.Address, &computer.PublicKey, &millis); err != nil {
			return nil, fmt.Errorf("scan another computer: %w", err)
		}
		if millis != 0 {
			computer.LastSyncAt = fromUnixMillis(millis)
		}
		computers = append(computers, computer)
	}
	return computers, rows.Err()
}

// RecordSync implements storage.ComputerIndex.
func (s *Store) RecordSync(ctx context.Context, computer event.Computer, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sync_computers (id, name, last_sync_at) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, last_sync_at = excluded.last_sync_at`, computer.ID, computer.Name, toUnixMillis(at))
	if err != nil {
		return fmt.Errorf("record the sync with %q: %w", computer.Label(), err)
	}
	return nil
}

// PairComputer implements storage.ComputerIndex.
func (s *Store) PairComputer(ctx context.Context, computer storage.SyncedComputer) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sync_computers (id, name, address, public_key) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, address = excluded.address, public_key = excluded.public_key`,
		computer.ID, computer.Name, computer.Address, computer.PublicKey)
	if err != nil {
		return fmt.Errorf("pair the computer %q: %w", computer.Label(), err)
	}
	return nil
}

// Acknowledged implements storage.ComputerIndex.
func (s *Store) Acknowledged(ctx context.Context, to string) (map[storage.ChangeStream]int64, error) {
	return s.cursors(ctx, to, cursorAcknowledged)
}

// RecordAcknowledged implements storage.ComputerIndex.
func (s *Store) RecordAcknowledged(ctx context.Context, to string, positions map[storage.ChangeStream]int64) error {
	return s.inTransaction(ctx, func(tx *sql.Tx) error {
		for stream, change := range positions {
			if err := setCursor(ctx, tx, to, stream, cursorAcknowledged, change); err != nil {
				return err
			}
		}
		return nil
	})
}

// RenumberChanges implements storage.ComputerIndex. The numbers move by at
// least the highest one, so none meets another on the way.
func (s *Store) RenumberChanges(ctx context.Context, stream storage.ChangeStream, after int64, from string) error {
	last, err := s.LastChange(ctx, stream)
	if err != nil {
		return err
	}
	table, step := changeTable(stream), max(after, last)
	return s.inTransaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET seq = seq + ?`, step); err != nil {
			return fmt.Errorf("renumber the changes of %q after %d: %w", stream, after, err)
		}
		if err := raiseSequence(ctx, tx, table, last+step); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE sync_cursors SET seq = ? WHERE computer = ? AND direction = ?`, storage.EverythingAgain, from, cursorReceived)
		if err != nil {
			return fmt.Errorf("ask %q for everything again: %w", from, err)
		}
		return setCursor(ctx, tx, from, storage.EveryStream, cursorReceived, storage.EverythingAgain)
	})
}

// raiseSequence sets where AUTOINCREMENT goes on from. A table never written
// to has no row there yet.
func raiseSequence(ctx context.Context, tx *sql.Tx, table string, last int64) error {
	result, err := tx.ExecContext(ctx, `UPDATE sqlite_sequence SET seq = ? WHERE name = ?`, last, table)
	if err != nil {
		return fmt.Errorf("raise the numbers of %s to %d: %w", table, last, err)
	}
	if updated, err := result.RowsAffected(); err != nil || updated > 0 {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sqlite_sequence (name, seq) VALUES (?, ?)`, table, last); err != nil {
		return fmt.Errorf("start the numbers of %s at %d: %w", table, last, err)
	}
	return nil
}
