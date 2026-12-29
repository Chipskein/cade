package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/chipskein/cade/internal/entity"
)

// A person whose face the user confirmed appears in every event showing the
// image, and in the image itself: entity.RoleAppears and
// entity.RelationAppearsIn, derived here from face_verdicts and not from the
// event, which knows nothing of faces.

var (
	appearsRole     = literal(string(entity.RoleAppears))
	appearsRelation = literal(string(entity.RelationAppearsIn))
)

// appearing selects the event, the person and the image of each confirmed
// face, for the events showing its image.
var appearing = ` FROM event_entities AS shown JOIN faces ON faces.image_id = shown.entity_id
	JOIN face_verdicts ON face_verdicts.face_id = faces.id AND face_verdicts.verdict = ` + confirmed + `
	WHERE shown.role = ` + showsRole

// concernsPeople says whether an event has a person linked, or shows an image
// while someone is named: every event saved asks it, and few pass.
var concernsPeople = `SELECT EXISTS(SELECT 1 FROM event_entities WHERE event_id = ? AND role = ` + appearsRole + `)
	OR (EXISTS(SELECT 1 FROM event_entities WHERE event_id = ? AND role = ` + showsRole + `) AND EXISTS(SELECT 1 FROM face_verdicts))`

// appearInImage links again the people confirmed in the image to the events
// showing it.
func appearInImage(ctx context.Context, tx *sql.Tx, imageID int64) error {
	if err := dropUnconfirmed(ctx, tx, ` AND event_id IN (SELECT event_id FROM event_entities WHERE role = `+showsRole+` AND entity_id = ?)`, imageID); err != nil {
		return err
	}
	return addConfirmed(ctx, tx, ` AND shown.entity_id = ?`, imageID)
}

// appearInEvent does the same once the event eventID was saved or edited,
// when it shows a copy of an image already named or stopped showing one. A
// file saved can also link messages to its image (linkAttachedImages), so
// every event showing the image is linked.
func appearInEvent(ctx context.Context, tx *sql.Tx, eventID int64) error {
	var concerned bool
	if err := tx.QueryRowContext(ctx, concernsPeople, eventID, eventID).Scan(&concerned); err != nil || !concerned {
		return err
	}
	if err := dropUnconfirmed(ctx, tx, ` AND event_id = ?`, eventID); err != nil {
		return err
	}
	return addConfirmed(ctx, tx, ` AND shown.entity_id IN (SELECT entity_id FROM event_entities WHERE event_id = ? AND role = `+showsRole+`)`, eventID)
}

func addConfirmed(ctx context.Context, tx *sql.Tx, scope string, args ...any) error {
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO event_entities (event_id, entity_id, role) SELECT DISTINCT shown.event_id, person_id, `+appearsRole+appearing+scope, args...)
	if err != nil {
		return fmt.Errorf("link the people in an image to its events: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO relationships (from_entity_id, relation, to_entity_id, source_event_id)
		SELECT DISTINCT person_id, `+appearsRelation+`, shown.entity_id, shown.event_id`+appearing+scope, args...)
	if err != nil {
		return fmt.Errorf("relate the people in an image to it: %w", err)
	}
	return nil
}

// dropUnconfirmed removes, among the links in scope, those whose face is no
// longer confirmed or shown, and the people left without any event.
func dropUnconfirmed(ctx context.Context, tx *sql.Tx, scope string, args ...any) error {
	stale := ` FROM event_entities WHERE role = ` + appearsRole + scope + ` AND (event_id, entity_id) NOT IN (SELECT shown.event_id, person_id` + appearing + `)`
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT entity_id`+stale, args...)
	if err != nil {
		return fmt.Errorf("find people who no longer appear: %w", err)
	}
	people, err := collectInt64s(rows)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM relationships WHERE relation = `+appearsRelation+
		` AND (source_event_id, from_entity_id) IN (SELECT event_id, entity_id`+stale+`)`, args...); err != nil {
		return fmt.Errorf("remove the relations of people who no longer appear: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE`+stale, args...); err != nil {
		return fmt.Errorf("unlink people who no longer appear: %w", err)
	}
	return deleteOrphanEntities(ctx, tx, people)
}
