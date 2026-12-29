package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"

	"github.com/chipskein/cade/internal/chunking"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/privacy"
)

// Until schema version 20, privacy.Event read every metadata value as an
// address, so prose with a "?" was stored escaped ("Bom%20dia? tudo certo")
// or without what followed the "?". The event's own text never was.

// lineBreaks end a description or a visible text inside an event's text.
// Only one-line texts were damaged: an address cannot hold a line break.
const lineBreaks = "\n" + chunking.PageSeparator

// restoreEscapedText (schema version 20) puts back the image texts and the
// file paths stored escaped. A text it cannot prove to be the original stays
// as it is.
func restoreEscapedText(ctx context.Context, tx *sql.Tx) error {
	if err := restoreRepresentations(ctx, tx); err != nil {
		return err
	}
	return restoreFilePaths(ctx, tx)
}

func restoreRepresentations(ctx context.Context, tx *sql.Tx) error {
	originals, err := originalRepresentations(ctx, tx)
	if err != nil {
		return err
	}
	for id, original := range originals {
		if _, err := tx.ExecContext(ctx, `UPDATE representations SET content = ? WHERE id = ?`, original, id); err != nil {
			return fmt.Errorf("restore the text of representation id %d: %w", id, err)
		}
	}
	return nil
}

// originalRepresentations finds, by representation id, the text to restore.
// It reads them all first: the single connection cannot write while a result
// set is open.
func originalRepresentations(ctx context.Context, tx *sql.Tx) (map[int64]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT representations.id, representations.content, events.content FROM representations
		JOIN event_entities ON event_entities.entity_id = representations.entity_id
		JOIN events ON events.id = event_entities.event_id`)
	if err != nil {
		return nil, fmt.Errorf("read representations with the text of their events: %w", err)
	}
	defer rows.Close()
	originals := map[int64]string{}
	for rows.Next() {
		var id int64
		var stored, eventText string
		if err := rows.Scan(&id, &stored, &eventText); err != nil {
			return nil, fmt.Errorf("scan representation with the text of its event: %w", err)
		}
		if original, found := originalLine(stored, eventText); found {
			originals[id] = original
		}
	}
	return originals, rows.Err()
}

// originalLine is the line of eventText that the old rule turned into stored,
// masked by the current one. A copy of an image described from an already
// escaped text holds that text too, hence the difference it asks for.
//
//	originalLine("Bom%20dia? sim", "a.png\nImagem: Bom dia? sim") // "Bom dia? sim", true
func originalLine(stored, eventText string) (string, bool) {
	lines := strings.FieldsFunc(eventText, func(char rune) bool { return strings.ContainsRune(lineBreaks, char) })
	for _, line := range lines {
		line = strings.TrimPrefix(line, event.ImageTextLabel)
		if line != stored && privacy.Text(privacy.URL(line)) == stored {
			original := privacy.MetadataValue(line)
			return original, original != stored
		}
	}
	return "", false
}

// restoreFilePaths matters beyond display: `ingest file` compares stored
// paths with the ones on disk, and would mark an escaped one as removed.
func restoreFilePaths(ctx context.Context, tx *sql.Tx) error {
	return forEachStoredEvent(ctx, tx, func(ctx context.Context, tx *sql.Tx, eventID int64, ev event.Event) error {
		escaped := ev.File().Path
		original, found := originalPath(ev)
		if !found {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE OR REPLACE file_modifications SET path = ? WHERE path = ?`, original, escaped); err != nil {
			return fmt.Errorf("restore path %q in the file history: %w", original, err)
		}
		ev.Metadata = mergeMetadata(ev.Metadata, event.Metadata{event.PathKey: original})
		return storeRestoredPath(ctx, tx, eventID, ev)
	})
}

// originalPath undoes the escaping of a file's path; the UID, derived from
// the path on disk, proves the result.
func originalPath(ev event.Event) (string, bool) {
	escaped := ev.File().Path
	if ev.Source != event.SourceFile || !strings.Contains(escaped, "?") {
		return "", false
	}
	path, query, _ := strings.Cut(escaped, "?")
	unescaped, err := url.PathUnescape(path)
	if err != nil {
		return "", false
	}
	original := unescaped + "?" + query
	return original, original != escaped && event.StableID(event.SourceFile, original) == ev.UID
}

func storeRestoredPath(ctx context.Context, tx *sql.Tx, eventID int64, ev event.Event) error {
	metadata, err := encodeMetadata(ev.Metadata)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE events SET metadata = ? WHERE id = ?`, metadata, eventID); err != nil {
		return fmt.Errorf("restore the path of event %q: %w", ev.UID, err)
	}
	if err := relinkEntities(ctx, tx, eventID, ev); err != nil {
		return err
	}
	return reindexEventIdentifier(ctx, tx, eventID, ev)
}
