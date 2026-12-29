package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/storage"
)

// MergeFaces implements storage.SyncBatch.
func (b syncBatch) MergeFaces(ctx context.Context, photo storage.SyncedFaces, from string) (bool, error) {
	var imageID int64
	var searched bool
	err := b.tx.QueryRowContext(ctx, `SELECT id, EXISTS(SELECT 1 FROM face_scans WHERE image_id = entities.id) FROM entities WHERE type = ? AND entity_key = ?`,
		string(entity.TypeImage), photo.ImageSHA256).Scan(&imageID, &searched)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find the photo %q of the faces received: %w", photo.ImageSHA256, err)
	}
	if !searched {
		if err := b.keepSearch(ctx, imageID, photo); err != nil {
			return false, err
		}
	}
	said, err := b.applyVerdicts(ctx, imageID, photo.Faces)
	if err != nil || searched {
		return said > 0, err
	}
	// All of it is the other computer's: it need not go back.
	_, err = b.tx.ExecContext(ctx, `UPDATE face_changes SET received_from = ? WHERE image_id = ?`, from, imageID)
	return true, err
}

func (b syncBatch) keepSearch(ctx context.Context, imageID int64, photo storage.SyncedFaces) error {
	if _, err := b.tx.ExecContext(ctx, `INSERT INTO face_scans (image_id, model) VALUES (?, ?)`, imageID, photo.Model); err != nil {
		return fmt.Errorf("mark photo %q searched on another computer: %w", photo.ImageSHA256, err)
	}
	faces := make([]face.Face, len(photo.Faces))
	for i, found := range photo.Faces {
		faces[i] = found.Face
	}
	return insertFaces(ctx, b.tx, imageID, photo.ImageSHA256, faces)
}

// applyVerdicts repeats here what was said there, face by face, by where each
// is: both computers may have searched the photo themselves.
func (b syncBatch) applyVerdicts(ctx context.Context, imageID int64, received []storage.SyncedFace) (int, error) {
	stored, err := storedFacesOf(ctx, b.tx, imageID)
	if err != nil {
		return 0, err
	}
	applied := 0
	for _, here := range stored {
		for _, there := range received {
			if !here.Box.SamePlace(there.Box) {
				continue
			}
			count, err := b.applyToFace(ctx, here.id, there.Verdicts)
			if err != nil {
				return applied, err
			}
			applied += count
		}
	}
	return applied, nil
}

func (b syncBatch) applyToFace(ctx context.Context, faceID int64, received []storage.SyncedVerdict) (int, error) {
	applied := 0
	for _, incoming := range received {
		stored, err := verdictsOn(ctx, b.tx, faceID)
		if err != nil {
			return applied, err
		}
		if !prevails(incoming, stored) {
			continue
		}
		if err := judgeFace(ctx, b.tx, faceID, incoming); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

// prevails compares incoming with what it would replace: what was said of the
// same person and, since a face is of one, whom it was confirmed as. The names
// decide between two things said at once, so every computer decides alike.
func prevails(incoming storage.SyncedVerdict, stored []storage.SyncedVerdict) bool {
	key := listing.NameKey(incoming.Person)
	for _, said := range stored {
		samePerson := listing.NameKey(said.Person) == key
		bothConfirmed := said.Verdict == storage.FaceConfirmed && incoming.Verdict == storage.FaceConfirmed
		if !samePerson && !bothConfirmed {
			continue
		}
		if order := incoming.JudgedAt.Compare(said.JudgedAt); order < 0 || (order == 0 && !winsTie(incoming, said)) {
			return false
		}
	}
	return true
}

func winsTie(incoming, said storage.SyncedVerdict) bool {
	mine, theirs := listing.NameKey(said.Person), listing.NameKey(incoming.Person)
	if mine != theirs {
		return theirs > mine
	}
	return incoming.Verdict < said.Verdict
}

// ForgetFace implements storage.SyncBatch.
func (b syncBatch) ForgetFace(ctx context.Context, gone storage.ForgottenFace, from string) (bool, error) {
	if err := logForgottenFace(ctx, b.tx, gone, from); err != nil {
		return false, err
	}
	var imageID int64
	err := b.tx.QueryRowContext(ctx, `SELECT id FROM entities WHERE type = ? AND entity_key = ?`, string(entity.TypeImage), gone.ImageSHA256).Scan(&imageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find the photo %q of a forgotten face: %w", gone.ImageSHA256, err)
	}
	stored, err := storedFacesOf(ctx, b.tx, imageID)
	if err != nil {
		return false, err
	}
	erased := false
	for _, found := range stored {
		if !found.Box.SamePlace(gone.Box) {
			continue
		}
		if _, err := b.tx.ExecContext(ctx, `DELETE FROM faces WHERE id = ?`, found.id); err != nil {
			return false, fmt.Errorf("erase face id %d, forgotten on %q: %w", found.id, from, err)
		}
		erased = true
	}
	return erased, dropUnconfirmed(ctx, b.tx, ``)
}

func logForgottenFace(ctx context.Context, tx *sql.Tx, gone storage.ForgottenFace, from string) error {
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO forgotten_faces (image_key, x, y, width, height, received_from) VALUES (?, ?, ?, ?, ?, ?)`,
		gone.ImageSHA256, gone.Box.X, gone.Box.Y, gone.Box.Width, gone.Box.Height, from)
	if err != nil {
		return fmt.Errorf("remember a face forgotten in photo %q: %w", gone.ImageSHA256, err)
	}
	return nil
}
