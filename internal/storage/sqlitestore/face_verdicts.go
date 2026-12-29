package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/storage"
)

// JudgeFace records what the user said and links the person to the events
// showing the image.
//
//	err := store.JudgeFace(ctx, stored.ID, "João Silva", storage.FaceConfirmed)
func (s *Store) JudgeFace(ctx context.Context, faceID int64, name string, verdict storage.FaceVerdict) error {
	return s.inTransaction(ctx, func(tx *sql.Tx) error {
		return judgeFace(ctx, tx, faceID, storage.SyncedVerdict{Person: name, Verdict: verdict, JudgedAt: time.Now()})
	})
}

func judgeFace(ctx context.Context, tx *sql.Tx, faceID int64, said storage.SyncedVerdict) error {
	name, verdict, judgedAt := said.Person, said.Verdict, toUnixMillis(said.JudgedAt)
	image, err := imageOfFace(ctx, tx, faceID)
	if err != nil {
		return err
	}
	person, err := upsertEntity(ctx, tx, entity.Ref{Type: entity.TypePerson, Key: listing.NameKey(name), Name: name})
	if err != nil {
		return fmt.Errorf("store person %q: %w", name, err)
	}
	if verdict == storage.FaceConfirmed {
		if _, err := tx.ExecContext(ctx, `DELETE FROM face_verdicts WHERE face_id = ? AND verdict = `+confirmed, faceID); err != nil {
			return fmt.Errorf("replace the person of face id %d: %w", faceID, err)
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO face_verdicts (face_id, person_id, verdict, judged_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (face_id, person_id) DO UPDATE SET verdict = excluded.verdict, judged_at = excluded.judged_at`, faceID, person, string(verdict), judgedAt)
	if err != nil {
		return fmt.Errorf("record face id %d as %s for %q: %w", faceID, verdict, name, err)
	}
	return appearInImage(ctx, tx, image)
}

func imageOfFace(ctx context.Context, tx *sql.Tx, faceID int64) (int64, error) {
	var image int64
	if err := tx.QueryRowContext(ctx, `SELECT image_id FROM faces WHERE id = ?`, faceID).Scan(&image); err != nil {
		return 0, fmt.Errorf("find face id %d, expected a stored one: %w", faceID, err)
	}
	return image, nil
}

// PeopleWithFaces lists the keys of the named people name matches.
func (s *Store) PeopleWithFaces(ctx context.Context, name string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT entity_key FROM entities WHERE type = ? AND instr(' ' || entity_key || ' ', ?) > 0
		AND id IN (SELECT person_id FROM face_verdicts WHERE verdict = `+confirmed+`) ORDER BY entity_key`,
		string(entity.TypePerson), " "+listing.NameKey(name)+" ")
	if err != nil {
		return nil, fmt.Errorf("find people with faces named %q: %w", name, err)
	}
	return collectStrings(rows)
}

// EventsShowingPerson lists the events the person was confirmed to appear in.
func (s *Store) EventsShowingPerson(ctx context.Context, personKey string) ([]event.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events WHERE events.id IN (
		SELECT event_id FROM event_entities JOIN entities ON entities.id = entity_id WHERE role = `+appearsRole+` AND type = ? AND entity_key = ?)
		ORDER BY occurred_at, id`, string(entity.TypePerson), personKey)
	if err != nil {
		return nil, fmt.Errorf("read the events showing %q: %w", personKey, err)
	}
	return collectEvents(rows)
}

// ForgetFacesOf deletes the person's confirmed faces, whole: the vector is
// the biometric data, not only the name on it. What was rejected for them
// goes too.
func (s *Store) ForgetFacesOf(ctx context.Context, personKey string) (int, error) {
	const ofPerson = ` = (SELECT id FROM entities WHERE type = ? AND entity_key = ?)`
	return s.forgetFaces(ctx, func(tx *sql.Tx) (int, error) {
		if err := rememberFaces(ctx, tx, `faces.id IN (SELECT face_id FROM face_verdicts WHERE verdict = `+confirmed+` AND person_id`+ofPerson+`)`,
			string(entity.TypePerson), personKey); err != nil {
			return 0, err
		}
		removed, err := deletedRows(ctx, tx, `DELETE FROM faces WHERE id IN (SELECT face_id FROM face_verdicts WHERE verdict = `+confirmed+` AND person_id`+ofPerson+`)`,
			string(entity.TypePerson), personKey)
		if err != nil {
			return 0, fmt.Errorf("delete the faces of %q: %w", personKey, err)
		}
		if _, err := deletedRows(ctx, tx, `DELETE FROM face_verdicts WHERE person_id`+ofPerson, string(entity.TypePerson), personKey); err != nil {
			return 0, fmt.Errorf("delete the verdicts on %q: %w", personKey, err)
		}
		return removed, nil
	})
}

// ForgetAllFaces empties the three tables.
func (s *Store) ForgetAllFaces(ctx context.Context) (int, error) {
	return s.forgetFaces(ctx, func(tx *sql.Tx) (int, error) {
		removed, err := deletedRows(ctx, tx, `DELETE FROM faces`)
		if err != nil {
			return 0, fmt.Errorf("delete every face: %w", err)
		}
		_, err = deletedRows(ctx, tx, `DELETE FROM face_scans`)
		return removed, err
	})
}

// forgetFaces runs erase, unlinks the people who no longer appear anywhere
// and returns the space to the disk, as every forget does.
func (s *Store) forgetFaces(ctx context.Context, erase func(tx *sql.Tx) (int, error)) (int, error) {
	removed := 0
	err := s.inTransaction(ctx, func(tx *sql.Tx) (err error) {
		if removed, err = erase(tx); err != nil {
			return err
		}
		return dropUnconfirmed(ctx, tx, ``)
	})
	if err != nil {
		return 0, err
	}
	return removed, s.compact(ctx)
}

func deletedRows(ctx context.Context, tx *sql.Tx, statement string, args ...any) (int, error) {
	result, err := tx.ExecContext(ctx, statement, args...)
	if err != nil {
		return 0, err
	}
	removed, err := result.RowsAffected()
	return int(removed), err
}
