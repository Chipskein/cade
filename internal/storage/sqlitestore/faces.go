package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	sqlitevec "github.com/asg017/sqlite-vec-go-bindings/cgo"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.FaceIndex = (*Store)(nil)

// Faces have tables of their own (PRIVACY, rule 3), and go with their image:
// the image's entity goes with its last event (ON DELETE CASCADE). The
// vectors are in a common table, not in vec0, which would leave the numbers
// of deleted ones in the file until `compact`; comparing every face takes
// milliseconds.
var createFaceTables = []string{`
CREATE TABLE IF NOT EXISTS face_scans (
	image_id INTEGER PRIMARY KEY REFERENCES entities(id) ON DELETE CASCADE,
	model    TEXT    NOT NULL
)`, `
CREATE TABLE IF NOT EXISTS faces (
	id         INTEGER PRIMARY KEY,
	image_id   INTEGER NOT NULL REFERENCES face_scans(image_id) ON DELETE CASCADE,
	number     INTEGER NOT NULL, -- from the left, from 1
	x          REAL    NOT NULL, -- the box, in fractions of the image's sides
	y          REAL    NOT NULL,
	width      REAL    NOT NULL,
	height     REAL    NOT NULL,
	confidence REAL    NOT NULL,
	vector     BLOB    NOT NULL, -- float32, length 1
	UNIQUE (image_id, number)
)`, `
CREATE TABLE IF NOT EXISTS face_verdicts (
	face_id   INTEGER NOT NULL REFERENCES faces(id) ON DELETE CASCADE,
	person_id INTEGER NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
	verdict   TEXT    NOT NULL, -- storage.FaceVerdict
	PRIMARY KEY (face_id, person_id)
)`,
	`CREATE INDEX IF NOT EXISTS face_verdicts_person ON face_verdicts (person_id, verdict)`,
}

// createFaces is schema version 22.
func createFaces(ctx context.Context, tx *sql.Tx) error {
	for _, statement := range createFaceTables {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("create face tables: %w", err)
		}
	}
	return nil
}

var (
	confirmed = literal(string(storage.FaceConfirmed))
	showsRole = literal(string(entity.RoleShows))
)

// presentFile selects the path of a file of this computer holding the image in
// imageID, preferring one still in its folder.
func presentFile(imageID string) string {
	return `(SELECT ` + eventMetadataField(event.PathKey) + ` FROM event_entities JOIN events ON events.id = event_entities.event_id
		WHERE event_entities.entity_id = ` + imageID + ` AND event_entities.role = ` + showsRole + ` AND events.source = ` + literal(string(event.SourceFile)) + ` AND ` + onThisComputer + `
		ORDER BY coalesce(` + eventMetadataField(event.RemovedAtKey) + `, '') <> '', events.id LIMIT 1)`
}

// ImagesWithoutFaceScan lists one present file of each image not searched.
func (s *Store) ImagesWithoutFaceScan(ctx context.Context) ([]storage.ImageFile, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT entities.entity_key, MIN(`+eventMetadataField(event.PathKey)+`)
		FROM events JOIN event_entities ON event_entities.event_id = events.id AND event_entities.role = `+showsRole+`
		JOIN entities ON entities.id = event_entities.entity_id AND entities.type = ?
		WHERE events.source = ? AND `+inItsFolder+`
		AND NOT EXISTS (SELECT 1 FROM face_scans WHERE image_id = entities.id)
		GROUP BY entities.id ORDER BY entities.id`, string(entity.TypeImage), string(event.SourceFile))
	if err != nil {
		return nil, fmt.Errorf("list images not searched for faces: %w", err)
	}
	defer rows.Close()
	var images []storage.ImageFile
	for rows.Next() {
		var image storage.ImageFile
		if err := rows.Scan(&image.SHA256, &image.Path); err != nil {
			return nil, fmt.Errorf("scan image not searched for faces: %w", err)
		}
		images = append(images, image)
	}
	return images, rows.Err()
}

// SaveFaces marks the image searched by model and keeps its faces.
//
//	err := store.SaveFaces(ctx, image.SHA256, "face_recognition_sface_2021dec.onnx", faces)
func (s *Store) SaveFaces(ctx context.Context, sha256, model string, faces []face.Face) error {
	return s.inTransaction(ctx, func(tx *sql.Tx) error {
		var imageID int64
		err := tx.QueryRowContext(ctx, `INSERT INTO face_scans (image_id, model) SELECT id, ? FROM entities WHERE type = ? AND entity_key = ? RETURNING image_id`,
			model, string(entity.TypeImage), sha256).Scan(&imageID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("mark image %q searched for faces, expected it not to be yet: %w", sha256, err)
		}
		return insertFaces(ctx, tx, imageID, sha256, faces)
	})
}

// insertFaces leaves out the ones the user forgot, here or on another computer.
func insertFaces(ctx context.Context, tx *sql.Tx, imageID int64, sha256 string, faces []face.Face) error {
	forgotten, err := forgottenBoxes(ctx, tx, sha256)
	if err != nil {
		return err
	}
	for i, found := range faces {
		if slices.ContainsFunc(forgotten, found.Box.SamePlace) {
			continue
		}
		if err := insertFace(ctx, tx, imageID, i+1, found); err != nil {
			return fmt.Errorf("store face %d of image %q: %w", i+1, sha256, err)
		}
	}
	return nil
}

func insertFace(ctx context.Context, tx *sql.Tx, imageID int64, number int, found face.Face) error {
	vector, err := sqlitevec.SerializeFloat32(found.Vector)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO faces (image_id, number, x, y, width, height, confidence, vector) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		imageID, number, found.Box.X, found.Box.Y, found.Box.Width, found.Box.Height, found.Confidence, vector)
	return err
}

// faceColumns are what scanFace reads of the faces of a query, whose image
// is joined as image.
var faceColumns = `faces.id, image.entity_key, coalesce(` + presentFile("image.id") + `, ''), faces.number, faces.x, faces.y, faces.width, faces.height, faces.confidence,
	coalesce((SELECT person.canonical_name FROM face_verdicts JOIN entities AS person ON person.id = person_id
		WHERE face_id = faces.id AND verdict = ` + confirmed + `), '')`

const facesOfImages = ` FROM faces JOIN entities AS image ON image.id = faces.image_id `

// scanFace leaves the vector out: only the comparisons, in SQL, read it.
func scanFace(row rowScanner, extra ...any) (storage.StoredFace, error) {
	var stored storage.StoredFace
	box := &stored.Box
	targets := append([]any{&stored.ID, &stored.Image.SHA256, &stored.Image.Path, &stored.Number, &box.X, &box.Y, &box.Width, &box.Height, &stored.Confidence, &stored.Person}, extra...)
	if err := row.Scan(targets...); err != nil {
		return stored, fmt.Errorf("scan face: %w", err)
	}
	return stored, nil
}

// FacesOfImage lists the faces of the image from the left.
func (s *Store) FacesOfImage(ctx context.Context, sha256 string) ([]storage.StoredFace, bool, error) {
	var searched bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM face_scans JOIN entities ON entities.id = image_id WHERE type = ? AND entity_key = ?)`,
		string(entity.TypeImage), sha256).Scan(&searched)
	if err != nil || !searched {
		return nil, false, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+faceColumns+facesOfImages+`WHERE image.type = ? AND image.entity_key = ? ORDER BY faces.number`,
		string(entity.TypeImage), sha256)
	if err != nil {
		return nil, false, fmt.Errorf("read the faces of image %q: %w", sha256, err)
	}
	defer rows.Close()
	var faces []storage.StoredFace
	for rows.Next() {
		stored, err := scanFace(rows)
		if err != nil {
			return nil, false, err
		}
		faces = append(faces, stored)
	}
	return faces, true, rows.Err()
}

// SimilarFaces ranks every other face by its similarity to faceID's.
func (s *Store) SimilarFaces(ctx context.Context, faceID int64, limit int) ([]storage.SimilarFace, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+faceColumns+`, 1 - vec_distance_cosine(faces.vector, (SELECT vector FROM faces WHERE id = ?)) AS similarity
		`+facesOfImages+`WHERE faces.id <> ? AND EXISTS (SELECT 1 FROM faces WHERE id = ?) ORDER BY similarity DESC, faces.id LIMIT ?`, faceID, faceID, faceID, limit)
	if err != nil {
		return nil, fmt.Errorf("find faces similar to face id %d: %w", faceID, err)
	}
	defer rows.Close()
	var similar []storage.SimilarFace
	for rows.Next() {
		var found storage.SimilarFace
		if found.StoredFace, err = scanFace(rows, &found.Similarity); err != nil {
			return nil, err
		}
		similar = append(similar, found)
	}
	return similar, rows.Err()
}

// suggestedFaces compares each unnamed face with every confirmed one,
// keeping the closest per person; a rejected pair is out.
var suggestedFaces = `WITH closest AS (
	SELECT unnamed.id AS face_id, person_id, MAX(1 - vec_distance_cosine(unnamed.vector, known.vector)) AS similarity
	FROM face_verdicts JOIN faces AS known ON known.id = face_verdicts.face_id AND face_verdicts.verdict = ` + confirmed + `
	JOIN faces AS unnamed ON NOT EXISTS (SELECT 1 FROM face_verdicts AS said
		WHERE said.face_id = unnamed.id AND (said.verdict = ` + confirmed + ` OR said.person_id = face_verdicts.person_id))
	WHERE ? = '' OR person_id = (SELECT id FROM entities WHERE type = ? AND entity_key = ?)
	GROUP BY unnamed.id, person_id
)
SELECT ` + faceColumns + `, closest.similarity, suggested.entity_key, suggested.canonical_name` + facesOfImages + `
JOIN closest ON closest.face_id = faces.id JOIN entities AS suggested ON suggested.id = closest.person_id
WHERE closest.similarity >= ? ORDER BY closest.similarity DESC, faces.id`

// SuggestFaces lists the unnamed faces that may be of a known person.
func (s *Store) SuggestFaces(ctx context.Context, personKey string, minSimilarity float64) ([]storage.FaceSuggestion, error) {
	rows, err := s.db.QueryContext(ctx, suggestedFaces, personKey, string(entity.TypePerson), personKey, minSimilarity)
	if err != nil {
		return nil, fmt.Errorf("suggest faces of %q: %w", personKey, err)
	}
	defer rows.Close()
	var suggestions []storage.FaceSuggestion
	for rows.Next() {
		var found storage.FaceSuggestion
		if found.StoredFace, err = scanFace(rows, &found.Similarity, &found.PersonKey, &found.PersonName); err != nil {
			return nil, err
		}
		suggestions = append(suggestions, found)
	}
	return suggestions, rows.Err()
}

// FaceCounts sums up the faces kept.
func (s *Store) FaceCounts(ctx context.Context) (storage.FaceCounts, error) {
	var counts storage.FaceCounts
	err := s.db.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM face_scans), (SELECT COUNT(*) FROM faces),
		(SELECT COUNT(*) FROM face_verdicts WHERE verdict = `+confirmed+`), (SELECT COUNT(DISTINCT person_id) FROM face_verdicts WHERE verdict = `+confirmed+`)`).
		Scan(&counts.Images, &counts.Faces, &counts.Named, &counts.People)
	if err != nil {
		return counts, fmt.Errorf("count faces: %w", err)
	}
	return counts, nil
}
