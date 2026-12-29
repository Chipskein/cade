package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.ChangeReader = (*Store)(nil)

// InstallationID implements storage.ChangeReader.
func (s *Store) InstallationID(ctx context.Context) (string, error) {
	return s.setting(ctx, installationIDSettingKey)
}

// changeTable is where a stream's changes are numbered.
func changeTable(stream storage.ChangeStream) string {
	switch stream {
	case storage.ForgottenStream:
		return "forget_changes"
	case storage.FacesStream:
		return "face_changes"
	case storage.ForgottenFacesStream:
		return "forgotten_faces"
	}
	return "event_changes"
}

// LastChange reads AUTOINCREMENT's own record, which remembers the numbers of
// rows already deleted.
func (s *Store) LastChange(ctx context.Context, stream storage.ChangeStream) (int64, error) {
	var last int64
	err := s.db.QueryRowContext(ctx, `SELECT seq FROM sqlite_sequence WHERE name = ?`, changeTable(stream)).Scan(&last)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read the last change of %q: %w", stream, err)
	}
	return last, nil
}

// Changes implements storage.ChangeReader.
func (s *Store) Changes(ctx context.Context, request storage.ChangeRequest) (storage.ChangePage, error) {
	last, err := s.LastChange(ctx, request.Stream)
	if err != nil {
		return storage.ChangePage{}, err
	}
	page, err := s.changesOf(ctx, request)
	if err != nil {
		return storage.ChangePage{}, err
	}
	found := len(page.Events) + len(page.Forgotten) + len(page.Faces) + len(page.ForgottenFaces)
	// Past the last one found there may be changes this computer has no use
	// for; the next request need not go over them again.
	if page.Done = found < request.Limit; page.Done {
		page.Next = max(last, request.After)
	}
	return page, nil
}

func (s *Store) changesOf(ctx context.Context, request storage.ChangeRequest) (storage.ChangePage, error) {
	switch request.Stream {
	case storage.ForgottenStream:
		return s.forgottenChanges(ctx, request)
	case storage.FacesStream:
		return s.faceChanges(ctx, request)
	case storage.ForgottenFacesStream:
		return s.forgottenFaceChanges(ctx, request)
	}
	return s.eventChanges(ctx, request)
}

// withoutEcho leaves out what came from the computer asking, unless it asks
// for everything again, having lost it.
const withoutEcho = ` AND (received_from <> ? OR ?)`

func (s *Store) forgottenChanges(ctx context.Context, request storage.ChangeRequest) (storage.ChangePage, error) {
	self, err := s.InstallationID(ctx)
	if err != nil {
		return storage.ChangePage{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT seq, source, computer, origin_uid FROM forget_changes WHERE seq > ?`+withoutEcho+` ORDER BY seq LIMIT ?`,
		request.After, request.For, request.Again, request.Limit)
	if err != nil {
		return storage.ChangePage{}, fmt.Errorf("read the events forgotten after change %d: %w", request.After, err)
	}
	defer rows.Close()
	var page storage.ChangePage
	for rows.Next() {
		var gone storage.ForgottenEvent
		if err := rows.Scan(&page.Next, &gone.Source, &gone.Computer, &gone.UID); err != nil {
			return storage.ChangePage{}, fmt.Errorf("scan forgotten event: %w", err)
		}
		if gone.Source == event.SourceFile && gone.Computer == "" {
			gone.Computer = self
		}
		page.Forgotten = append(page.Forgotten, gone)
	}
	return page, rows.Err()
}

// changedEvent is a row of event_changes with its event.
type changedEvent struct {
	eventID int64
	seq     int64
	event   event.Event
}

func (s *Store) eventChanges(ctx context.Context, request storage.ChangeRequest) (storage.ChangePage, error) {
	changed, err := s.changedEvents(ctx, request)
	if err != nil {
		return storage.ChangePage{}, err
	}
	self, err := s.InstallationID(ctx)
	if err != nil {
		return storage.ChangePage{}, err
	}
	var page storage.ChangePage
	for _, change := range changed {
		synced, err := s.syncedEvent(ctx, self, change)
		if err != nil {
			return storage.ChangePage{}, err
		}
		page.Events, page.Next = append(page.Events, synced), change.seq
	}
	return page, nil
}

func (s *Store) changedEvents(ctx context.Context, request storage.ChangeRequest) ([]changedEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+`, events.id, seq FROM event_changes JOIN events ON events.id = event_id
		WHERE seq > ? AND events.source = ?`+withoutEcho+` ORDER BY seq LIMIT ?`,
		request.After, string(request.Stream), request.For, request.Again, request.Limit)
	if err != nil {
		return nil, fmt.Errorf("read the %s events after change %d: %w", request.Stream, request.After, err)
	}
	defer rows.Close()
	var changed []changedEvent
	for rows.Next() {
		var change changedEvent
		if change.event, err = scanEvent(rows, &change.eventID, &change.seq); err != nil {
			return nil, err
		}
		changed = append(changed, change)
	}
	return changed, rows.Err()
}

func (s *Store) syncedEvent(ctx context.Context, self string, change changedEvent) (storage.SyncedEvent, error) {
	synced := storage.SyncedEvent{Event: change.event, Change: change.seq}
	var err error
	if synced.Representations, err = s.representationsShownBy(ctx, change.eventID); err != nil {
		return storage.SyncedEvent{}, err
	}
	if synced.Chunks, err = s.syncedChunks(ctx, change.event.UID); err != nil {
		return storage.SyncedEvent{}, err
	}
	if change.event.Source != event.SourceFile {
		return synced, nil
	}
	if synced.Origin, err = s.fileOrigin(ctx, self, change); err != nil {
		return storage.SyncedEvent{}, err
	}
	synced.FileVersions, err = s.versionsOfFile(ctx, change.event)
	return synced, err
}

// fileOrigin is the file as its computer knows it: this one, whose latest word
// on the file is the change being sent, or the one it came from.
func (s *Store) fileOrigin(ctx context.Context, self string, change changedEvent) (storage.FileOrigin, error) {
	if !change.event.IsFromElsewhere() {
		return storage.FileOrigin{Computer: event.Computer{ID: self}, UID: change.event.UID, Version: change.seq}, nil
	}
	origin := storage.FileOrigin{Computer: change.event.Computer()}
	err := s.db.QueryRowContext(ctx, `SELECT origin_uid, version FROM files_elsewhere WHERE event_id = ?`, change.eventID).Scan(&origin.UID, &origin.Version)
	if err != nil {
		return origin, fmt.Errorf("read where the file of event %q came from: %w", change.event.UID, err)
	}
	return origin, nil
}

func (s *Store) representationsShownBy(ctx context.Context, eventID int64) ([]storage.OwnedRepresentation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT entities.type, entities.entity_key, modality, kind, model, revision, content
		FROM event_entities JOIN entities ON entities.id = event_entities.entity_id
		JOIN representations ON representations.entity_id = entities.id
		WHERE event_id = ? ORDER BY 1, 2, 3, 4`, eventID)
	if err != nil {
		return nil, fmt.Errorf("read what was derived from event id %d: %w", eventID, err)
	}
	defer rows.Close()
	var owned []storage.OwnedRepresentation
	for rows.Next() {
		var rep storage.OwnedRepresentation
		if err := rows.Scan(&rep.Owner.Type, &rep.Owner.Key, &rep.Modality, &rep.Kind, &rep.Model, &rep.Revision, &rep.Content); err != nil {
			return nil, fmt.Errorf("scan what was derived from event id %d: %w", eventID, err)
		}
		owned = append(owned, rep)
	}
	return owned, rows.Err()
}

func (s *Store) syncedChunks(ctx context.Context, uid string) ([]storage.SyncedChunk, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT chunks.id, ordinal, char_start, char_end FROM chunks
		JOIN events ON `+chunkEvents+` WHERE events.uid = ? ORDER BY ordinal`, uid)
	if err != nil {
		return nil, fmt.Errorf("read chunks of event %q: %w", uid, err)
	}
	ids, chunks, err := scanChunks(rows)
	if err != nil {
		return nil, err
	}
	synced := make([]storage.SyncedChunk, len(chunks))
	for i, chunk := range chunks {
		synced[i] = storage.SyncedChunk{Ordinal: chunk.Ordinal, Start: chunk.Start, End: chunk.End}
		if synced[i].Vector, err = chunkVectorBlob(ctx, s.db, ids[i]); err != nil {
			return nil, err
		}
	}
	return synced, nil
}

func (s *Store) versionsOfFile(ctx context.Context, file event.Event) ([]storage.FileModification, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT modified_at, size FROM file_modifications WHERE computer = ? AND path = ? ORDER BY modified_at`,
		file.Computer().ID, file.File().Path)
	if err != nil {
		return nil, fmt.Errorf("read the versions of %q: %w", file.FileKey(), err)
	}
	defer rows.Close()
	var versions []storage.FileModification
	for rows.Next() {
		var millis int64
		version := storage.FileModification{Path: file.File().Path}
		if err := rows.Scan(&millis, &version.Size); err != nil {
			return nil, fmt.Errorf("scan a version of %q: %w", file.FileKey(), err)
		}
		version.ModifiedAt = fromUnixMillis(millis)
		versions = append(versions, version)
	}
	return versions, rows.Err()
}
