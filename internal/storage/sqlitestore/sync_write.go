package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/chipskein/cade/internal/representation"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.ChangeWriter = (*Store)(nil)

// syncBatch writes as an event batch does, and marks each write as received.
type syncBatch struct {
	*eventBatch
}

// BeginSync implements storage.ChangeWriter.
func (s *Store) BeginSync(ctx context.Context) (storage.SyncBatch, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin sync batch: %w", err)
	}
	return syncBatch{&eventBatch{tx: tx}}, nil
}

// FinishSync implements storage.ChangeWriter.
func (s *Store) FinishSync(ctx context.Context, forgotten int) error {
	if forgotten == 0 {
		return s.EraseReplacedWords(ctx)
	}
	return s.compact(ctx)
}

func (b syncBatch) ReceiptOf(ctx context.Context, uid string) (storage.Receipt, error) {
	var receipt storage.Receipt
	err := b.tx.QueryRowContext(ctx, `SELECT received_from, received_seq, coalesce(version, 0) FROM events
		JOIN event_changes ON event_changes.event_id = events.id LEFT JOIN files_elsewhere ON files_elsewhere.event_id = events.id
		WHERE uid = ?`, uid).Scan(&receipt.From, &receipt.Change, &receipt.FileVersion)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return receipt, fmt.Errorf("read how event %q got here: %w", uid, err)
	}
	return receipt, nil
}

func (b syncBatch) SaveSynced(ctx context.Context, synced storage.SyncedEvent, from string) error {
	chunks, err := b.chunksFor(ctx, synced)
	if err != nil {
		return err
	}
	inserted, err := saveEventIn(ctx, b.tx, synced.Event, chunks)
	if err != nil {
		return err
	}
	if !inserted {
		if err := updateEventIn(ctx, b.tx, synced.Event, chunks); err != nil {
			return err
		}
	}
	for _, rep := range synced.Representations {
		if err := mergeRepresentation(ctx, b.tx, rep); err != nil {
			return err
		}
	}
	return b.recordOrigin(ctx, synced, from)
}

// chunksFor falls back to the chunks this database has for the same text: a
// computer with another embedding model sends none, and the event would lose
// its vectors when only its metadata changed.
func (b syncBatch) chunksFor(ctx context.Context, synced storage.SyncedEvent) ([]storage.Chunk, error) {
	if len(synced.Chunks) == 0 {
		chunks, _, err := storedChunksForContent(ctx, b.tx, synced.Event.Content)
		return chunks, err
	}
	chunks := make([]storage.Chunk, len(synced.Chunks))
	for i, chunk := range synced.Chunks {
		chunks[i] = storage.Chunk{Ordinal: chunk.Ordinal, Start: chunk.Start, End: chunk.End, Vector: decodeInt8Vector(chunk.Vector)}
	}
	return chunks, nil
}

// recordOrigin keeps who sent the event, not to send it back, and, of a file
// of another computer, what tells its next version apart.
func (b syncBatch) recordOrigin(ctx context.Context, synced storage.SyncedEvent, from string) error {
	uid := synced.Event.UID
	if _, err := b.tx.ExecContext(ctx, `UPDATE event_changes SET received_from = ?, received_seq = ? WHERE event_id = (SELECT id FROM events WHERE uid = ?)`, from, synced.Change, uid); err != nil {
		return fmt.Errorf("record that event %q came from %q: %w", uid, from, err)
	}
	for _, version := range synced.FileVersions {
		if _, err := b.tx.ExecContext(ctx, `INSERT OR IGNORE INTO file_modifications (computer, path, modified_at, size) VALUES (?, ?, ?, ?)`,
			synced.Event.Computer().ID, version.Path, toUnixMillis(version.ModifiedAt), version.Size); err != nil {
			return fmt.Errorf("store a version of the file of event %q: %w", uid, err)
		}
	}
	if !synced.Event.IsFromElsewhere() {
		return nil
	}
	_, err := b.tx.ExecContext(ctx, `INSERT INTO files_elsewhere (event_id, computer, origin_uid, version) SELECT id, ?, ?, ? FROM events WHERE uid = ?
		ON CONFLICT (event_id) DO UPDATE SET version = excluded.version`, synced.Origin.Computer.ID, synced.Origin.UID, synced.Origin.Version, uid)
	if err != nil {
		return fmt.Errorf("record where the file of event %q is: %w", uid, err)
	}
	return nil
}

// mergeRepresentation keeps the better of two texts for the same image, audio
// or video, which both computers may have derived. One whose entity no stored
// event refers to is left out.
func mergeRepresentation(ctx context.Context, tx *sql.Tx, incoming storage.OwnedRepresentation) error {
	var entityID int64
	var model, content sql.NullString
	var revision sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT entities.id, model, revision, content FROM entities
		LEFT JOIN representations ON entity_id = entities.id AND modality = ? AND kind = ? WHERE type = ? AND entity_key = ?`,
		string(incoming.Modality), string(incoming.Kind), string(incoming.Owner.Type), incoming.Owner.Key).Scan(&entityID, &model, &revision, &content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the %s of %s %q: %w", incoming.Kind, incoming.Owner.Type, incoming.Owner.Key, err)
	}
	stored := representation.Representation{Model: model.String, Revision: int(revision.Int64), Content: content.String}
	if model.Valid && !incoming.Supersedes(stored) {
		return nil
	}
	_, err = saveRepresentation(ctx, tx, incoming.Owner, incoming.Representation)
	return err
}

func (b syncBatch) ForgetSynced(ctx context.Context, uid string, gone storage.ForgottenEvent, from string) (bool, error) {
	_, found, err := eraseEvent(ctx, b.tx, uid)
	if err != nil {
		return false, err
	}
	if _, err := b.tx.ExecContext(ctx, `INSERT OR IGNORE INTO forgotten_events (uid, forgotten_at) VALUES (?, ?)`, uid, time.Now().UnixMilli()); err != nil {
		return false, fmt.Errorf("remember the forgotten event %q: %w", uid, err)
	}
	computer := gone.Computer
	if gone.UID == uid {
		computer = ""
	}
	return found, logForgotten(ctx, b.tx, erasedEvent{uid: uid, source: gone.Source, computer: computer, originUID: gone.UID}, from)
}

func (b syncBatch) SetReceived(ctx context.Context, from string, stream storage.ChangeStream, change int64) error {
	return setCursor(ctx, b.tx, from, stream, cursorReceived, change)
}

func setCursor(ctx context.Context, writer statementRunner, computer string, stream storage.ChangeStream, direction string, change int64) error {
	_, err := writer.ExecContext(ctx, `INSERT INTO sync_cursors (computer, stream, direction, seq) VALUES (?, ?, ?, ?)
		ON CONFLICT (computer, stream, direction) DO UPDATE SET seq = excluded.seq`, computer, string(stream), direction, change)
	if err != nil {
		return fmt.Errorf("record change %d of %q as %s by or from %q: %w", change, stream, direction, computer, err)
	}
	return nil
}

// Received implements storage.ChangeWriter.
func (s *Store) Received(ctx context.Context, from string) (map[storage.ChangeStream]int64, error) {
	return s.cursors(ctx, from, cursorReceived)
}

func (s *Store) cursors(ctx context.Context, computer, direction string) (map[storage.ChangeStream]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT stream, seq FROM sync_cursors WHERE computer = ? AND direction = ?`, computer, direction)
	if err != nil {
		return nil, fmt.Errorf("read the changes %s for %q: %w", direction, computer, err)
	}
	defer rows.Close()
	positions := map[storage.ChangeStream]int64{}
	for rows.Next() {
		var stream storage.ChangeStream
		var change int64
		if err := rows.Scan(&stream, &change); err != nil {
			return nil, fmt.Errorf("scan a position of %q: %w", computer, err)
		}
		positions[stream] = change
	}
	return positions, rows.Err()
}
