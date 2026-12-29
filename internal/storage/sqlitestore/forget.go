package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

// eventsPerForget bounds one transaction of a long forget, so an ingestion
// running meanwhile waits less than its busy timeout.
const eventsPerForget = 200

// forgetReach says whether a deletion is also for the user's other computers.
type forgetReach bool

const (
	forgetEverywhere forgetReach = true
	forgetHere       forgetReach = false
)

// DeleteEvent permanently removes one event and records only its UID for reingest suppression.
func (s *Store) DeleteEvent(ctx context.Context, uid string) (bool, error) {
	removed, err := s.ForgetEvents(ctx, []string{uid}, nil)
	return removed > 0, err
}

// ForgetEvents implements storage.EventForgetter.
func (s *Store) ForgetEvents(ctx context.Context, uids []string, progress storage.ForgetProgress) (int, error) {
	return s.eraseEvents(ctx, uids, forgetEverywhere, progress)
}

// eraseEvents erases in several transactions and compacts once: rewriting the
// file per event took seconds each. What an interruption left erased is
// compacted too, since the user asked for it to leave the disk.
func (s *Store) eraseEvents(ctx context.Context, uids []string, reach forgetReach, progress storage.ForgetProgress) (int, error) {
	removed := 0
	var failure error
	for start := 0; start < len(uids) && failure == nil; start += eventsPerForget {
		batch := uids[start:min(start+eventsPerForget, len(uids))]
		var erased int
		erased, failure = s.eraseBatch(ctx, batch, reach)
		removed += erased
		reportForgotten(progress, start, len(batch), failure)
	}
	if removed == 0 {
		return 0, failure
	}
	return removed, errors.Join(failure, s.compact(context.WithoutCancel(ctx)))
}

func reportForgotten(progress storage.ForgetProgress, start, count int, failure error) {
	if progress == nil || failure != nil {
		return
	}
	for i := range count {
		progress(start + i + 1)
	}
}

func (s *Store) eraseBatch(ctx context.Context, uids []string, reach forgetReach) (int, error) {
	removed := 0
	err := s.inTransaction(ctx, func(tx *sql.Tx) error {
		for _, uid := range uids {
			erased, found, err := eraseEvent(ctx, tx, uid)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			removed++
			if err := rememberForgotten(ctx, tx, erased, reach); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return removed, nil
}

// erasedEvent is what is left to know of an event once it is erased.
type erasedEvent struct {
	uid       string
	source    event.Source
	computer  string // where its file is; empty means here
	originUID string // its UID there
}

// eraseEvent deletes the event, what was derived from it, and the versions of
// its file; found is false when it is not stored.
func eraseEvent(ctx context.Context, tx *sql.Tx, uid string) (erasedEvent, bool, error) {
	stored, found, err := storedEvent(ctx, tx, uid)
	if err != nil || !found {
		return erasedEvent{}, false, err
	}
	erased := erasedEvent{uid: uid, source: stored.Source, computer: stored.Computer().ID, originUID: uid}
	if stored.IsFromElsewhere() {
		if erased.originUID, err = originUIDOf(ctx, tx, uid); err != nil {
			return erasedEvent{}, false, err
		}
	}
	return erased, true, eraseStored(ctx, tx, stored)
}

func originUIDOf(ctx context.Context, tx *sql.Tx, uid string) (string, error) {
	var originUID string
	err := tx.QueryRowContext(ctx, `SELECT origin_uid FROM files_elsewhere JOIN events ON events.id = event_id WHERE uid = ?`, uid).Scan(&originUID)
	if err != nil {
		return "", fmt.Errorf("read the UID event %q has on its computer: %w", uid, err)
	}
	return originUID, nil
}

func eraseStored(ctx context.Context, tx *sql.Tx, stored event.Event) error {
	var eventID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM events WHERE uid = ?`, stored.UID).Scan(&eventID); err != nil {
		return fmt.Errorf("find event %q to forget: %w", stored.UID, err)
	}
	key, err := storedTextKey(ctx, tx, eventID)
	if err != nil {
		return err
	}
	if err := unindexEventIdentifier(ctx, tx, eventID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM event_people WHERE event_id = ?`, eventID); err != nil {
		return fmt.Errorf("delete the people of event %q: %w", stored.UID, err)
	}
	if err := unlinkEntities(ctx, tx, eventID); err != nil {
		return err
	}
	if err := eraseFileVersions(ctx, tx, stored); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE id = ?`, eventID); err != nil {
		return fmt.Errorf("delete event %q: %w", stored.UID, err)
	}
	return releaseText(ctx, tx, key)
}

func eraseFileVersions(ctx context.Context, tx *sql.Tx, stored event.Event) error {
	if stored.Source != event.SourceFile {
		return nil
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM file_modifications WHERE computer = ? AND path = ?`, stored.Computer().ID, stored.File().Path)
	if err != nil {
		return fmt.Errorf("delete the versions of the file of event %q: %w", stored.UID, err)
	}
	return nil
}

// rememberForgotten keeps the UID, so no ingestion brings the event back, and
// numbers the deletion when the other computers must learn of it.
func rememberForgotten(ctx context.Context, tx *sql.Tx, erased erasedEvent, reach forgetReach) error {
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO forgotten_events(uid, forgotten_at) VALUES (?, ?)`, erased.uid, time.Now().UnixMilli()); err != nil {
		return fmt.Errorf("remember the forgotten event %q: %w", erased.uid, err)
	}
	if reach == forgetHere {
		return nil
	}
	return logForgotten(ctx, tx, erased, "")
}

// logForgotten numbers a deletion once: hearing of it again from another
// computer does not send it around again.
func logForgotten(ctx context.Context, tx *sql.Tx, erased erasedEvent, receivedFrom string) error {
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO forget_changes (uid, source, computer, origin_uid, received_from) VALUES (?, ?, ?, ?, ?)`,
		erased.uid, string(erased.source), erased.computer, erased.originUID, receivedFrom)
	if err != nil {
		return fmt.Errorf("number the forgotten event %q: %w", erased.uid, err)
	}
	return nil
}

// releaseForgotten runs when a whole source is deleted to be ingested again,
// which also undoes the forgets. Once the database has synced, a forgotten
// event stays forgotten: the other computers were told so. What they still
// hold of the source comes back on the next sync.
func releaseForgotten(ctx context.Context, tx *sql.Tx, source event.Source) error {
	var synced bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sync_computers)`).Scan(&synced); err != nil {
		return fmt.Errorf("look for computers already synced: %w", err)
	}
	if !synced {
		return executeAll(ctx, tx, []string{`DELETE FROM forgotten_events`, `DELETE FROM forget_changes`, `DELETE FROM forgotten_faces`})
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM forgotten_events WHERE uid NOT IN (SELECT uid FROM forget_changes)`); err != nil {
		return fmt.Errorf("release the events forgotten only here: %w", err)
	}
	// A computer that never sent any of the source has no position yet: what
	// it holds came from here.
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO sync_cursors (computer, stream, direction, seq) SELECT id, ?, ?, ? FROM sync_computers`, string(source), cursorReceived, storage.EverythingAgain); err != nil {
		return fmt.Errorf("ask for the %s events again: %w", source, err)
	}
	return nil
}

// The two ways a sync_cursors row reads: how far this computer received the
// other's changes, and how far the other said it received this one's.
const (
	cursorReceived     = "received"
	cursorAcknowledged = "acknowledged"
)
