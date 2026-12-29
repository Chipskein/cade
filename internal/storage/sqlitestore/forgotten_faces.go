package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/chipskein/cade/internal/face"
)

// A forgotten face leaves where it was in its photo, so it is erased on the
// other computers too and no new search brings it back (#124).

func forgottenBoxes(ctx context.Context, tx *sql.Tx, sha256 string) ([]face.Box, error) {
	rows, err := tx.QueryContext(ctx, `SELECT x, y, width, height FROM forgotten_faces WHERE image_key = ?`, sha256)
	if err != nil {
		return nil, fmt.Errorf("read the faces forgotten in image %q: %w", sha256, err)
	}
	defer rows.Close()
	var boxes []face.Box
	for rows.Next() {
		var box face.Box
		if err := rows.Scan(&box.X, &box.Y, &box.Width, &box.Height); err != nil {
			return nil, fmt.Errorf("scan a face forgotten in image %q: %w", sha256, err)
		}
		boxes = append(boxes, box)
	}
	return boxes, rows.Err()
}

// rememberFaces keeps where the faces of condition are, before they go.
func rememberFaces(ctx context.Context, tx *sql.Tx, condition string, args ...any) error {
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO forgotten_faces (image_key, x, y, width, height)
		SELECT entity_key, x, y, width, height FROM faces JOIN entities ON entities.id = image_id WHERE `+condition, args...)
	if err != nil {
		return fmt.Errorf("remember where the forgotten faces were: %w", err)
	}
	return nil
}
