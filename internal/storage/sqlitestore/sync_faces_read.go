package sqlitestore

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
)

// faceChanges reads the photos whose faces changed, each as it is now.
func (s *Store) faceChanges(ctx context.Context, request storage.ChangeRequest) (storage.ChangePage, error) {
	page, images, err := s.changedImages(ctx, request)
	if err != nil {
		return storage.ChangePage{}, err
	}
	for i, imageID := range images {
		if page.Faces[i].Faces, err = syncedFacesOf(ctx, s.db, imageID); err != nil {
			return storage.ChangePage{}, err
		}
	}
	return page, nil
}

func (s *Store) changedImages(ctx context.Context, request storage.ChangeRequest) (storage.ChangePage, []int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT seq, face_scans.image_id, entity_key, model FROM face_changes
		JOIN face_scans ON face_scans.image_id = face_changes.image_id JOIN entities ON entities.id = face_scans.image_id
		WHERE seq > ?`+withoutEcho+` ORDER BY seq LIMIT ?`, request.After, request.For, request.Again, request.Limit)
	if err != nil {
		return storage.ChangePage{}, nil, fmt.Errorf("read the photos searched after change %d: %w", request.After, err)
	}
	defer rows.Close()
	var page storage.ChangePage
	var images []int64
	for rows.Next() {
		var imageID int64
		var photo storage.SyncedFaces
		if err := rows.Scan(&page.Next, &imageID, &photo.ImageSHA256, &photo.Model); err != nil {
			return storage.ChangePage{}, nil, fmt.Errorf("scan a searched photo: %w", err)
		}
		page.Faces, images = append(page.Faces, photo), append(images, imageID)
	}
	return page, images, rows.Err()
}

func syncedFacesOf(ctx context.Context, db queryer, imageID int64) ([]storage.SyncedFace, error) {
	stored, err := storedFacesOf(ctx, db, imageID)
	if err != nil {
		return nil, err
	}
	faces := make([]storage.SyncedFace, len(stored))
	for i, found := range stored {
		faces[i].Face = found.Face
		if faces[i].Verdicts, err = verdictsOn(ctx, db, found.id); err != nil {
			return nil, err
		}
	}
	return faces, nil
}

// identifiedFace is a face with its row and vector.
type identifiedFace struct {
	id int64
	face.Face
}

func storedFacesOf(ctx context.Context, db queryer, imageID int64) ([]identifiedFace, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, x, y, width, height, confidence, vector FROM faces WHERE image_id = ? ORDER BY number`, imageID)
	if err != nil {
		return nil, fmt.Errorf("read the faces of image id %d: %w", imageID, err)
	}
	defer rows.Close()
	var faces []identifiedFace
	for rows.Next() {
		var found identifiedFace
		var vector []byte
		if err := rows.Scan(&found.id, &found.Box.X, &found.Box.Y, &found.Box.Width, &found.Box.Height, &found.Confidence, &vector); err != nil {
			return nil, fmt.Errorf("scan a face of image id %d: %w", imageID, err)
		}
		found.Vector = decodeFloat32Vector(vector)
		faces = append(faces, found)
	}
	return faces, rows.Err()
}

// decodeFloat32Vector reads what sqlitevec.SerializeFloat32 wrote.
func decodeFloat32Vector(encoded []byte) []float32 {
	const size = 4
	vector := make([]float32, len(encoded)/size)
	for i := range vector {
		vector[i] = math.Float32frombits(binary.LittleEndian.Uint32(encoded[i*size:]))
	}
	return vector
}

func verdictsOn(ctx context.Context, db queryer, faceID int64) ([]storage.SyncedVerdict, error) {
	rows, err := db.QueryContext(ctx, `SELECT canonical_name, verdict, judged_at FROM face_verdicts JOIN entities ON entities.id = person_id
		WHERE face_id = ? ORDER BY entity_key`, faceID)
	if err != nil {
		return nil, fmt.Errorf("read what was said of face id %d: %w", faceID, err)
	}
	defer rows.Close()
	var verdicts []storage.SyncedVerdict
	for rows.Next() {
		var said storage.SyncedVerdict
		var millis int64
		if err := rows.Scan(&said.Person, &said.Verdict, &millis); err != nil {
			return nil, fmt.Errorf("scan what was said of face id %d: %w", faceID, err)
		}
		said.JudgedAt = fromUnixMillis(millis)
		verdicts = append(verdicts, said)
	}
	return verdicts, rows.Err()
}

func (s *Store) forgottenFaceChanges(ctx context.Context, request storage.ChangeRequest) (storage.ChangePage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT seq, image_key, x, y, width, height FROM forgotten_faces WHERE seq > ?`+withoutEcho+` ORDER BY seq LIMIT ?`,
		request.After, request.For, request.Again, request.Limit)
	if err != nil {
		return storage.ChangePage{}, fmt.Errorf("read the faces forgotten after change %d: %w", request.After, err)
	}
	defer rows.Close()
	var page storage.ChangePage
	for rows.Next() {
		var gone storage.ForgottenFace
		if err := rows.Scan(&page.Next, &gone.ImageSHA256, &gone.Box.X, &gone.Box.Y, &gone.Box.Width, &gone.Box.Height); err != nil {
			return storage.ChangePage{}, fmt.Errorf("scan a forgotten face: %w", err)
		}
		page.ForgottenFaces = append(page.ForgottenFaces, gone)
	}
	return page, rows.Err()
}
