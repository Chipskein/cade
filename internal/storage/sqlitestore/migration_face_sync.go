package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
)

// What `cade sync` needs to know of the faces (#124). A photo is numbered
// whenever it is searched or something is said of a face in it. A forgotten
// face leaves its place in the photo behind, and nothing of what it looks like.
var createFaceSyncTables = []string{`
CREATE TABLE IF NOT EXISTS face_changes (
	seq           INTEGER PRIMARY KEY AUTOINCREMENT,
	image_id      INTEGER NOT NULL UNIQUE REFERENCES face_scans(image_id) ON DELETE CASCADE,
	received_from TEXT    NOT NULL DEFAULT ''
)`, `
CREATE TABLE IF NOT EXISTS forgotten_faces (
	seq           INTEGER PRIMARY KEY AUTOINCREMENT,
	image_key     TEXT    NOT NULL, -- SHA-256 of the image
	x             REAL    NOT NULL, -- the box, as in faces
	y             REAL    NOT NULL,
	width         REAL    NOT NULL,
	height        REAL    NOT NULL,
	received_from TEXT    NOT NULL DEFAULT '',
	UNIQUE (image_key, x, y, width, height)
)`,
	`CREATE TRIGGER IF NOT EXISTS image_searched AFTER INSERT ON face_scans BEGIN
	INSERT INTO face_changes (image_id) VALUES (NEW.image_id);
END`,
	numberFaceVerdict(`face_judged`, `INSERT`),
	numberFaceVerdict(`face_judged_again`, `UPDATE`),
	`INSERT OR IGNORE INTO face_changes (image_id) SELECT image_id FROM face_scans ORDER BY image_id`,
}

func numberFaceVerdict(trigger, write string) string {
	return `CREATE TRIGGER IF NOT EXISTS ` + trigger + ` AFTER ` + write + ` ON face_verdicts BEGIN
	DELETE FROM face_changes WHERE image_id = (SELECT image_id FROM faces WHERE id = NEW.face_id);
	INSERT INTO face_changes (image_id) SELECT image_id FROM faces WHERE id = NEW.face_id;
END`
}

// createFaceSync is schema version 24. What was said before it has no time, so
// anything said later, on any computer, prevails.
func createFaceSync(ctx context.Context, tx *sql.Tx) error {
	var timed bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info('face_verdicts') WHERE name = 'judged_at')`).Scan(&timed)
	if err != nil {
		return fmt.Errorf("read the columns of face_verdicts: %w", err)
	}
	if !timed {
		if _, err := tx.ExecContext(ctx, `ALTER TABLE face_verdicts ADD COLUMN judged_at INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("add the time of each face verdict: %w", err)
		}
	}
	if err := executeAll(ctx, tx, createFaceSyncTables); err != nil {
		return fmt.Errorf("create the tables of face sync: %w", err)
	}
	return nil
}
