package sqlitestore

import (
	"context"
	"fmt"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/representation"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.VideoIndex = (*Store)(nil)

// mostRead puts first the copy with more of the video read: another may still
// wait for one of the models.
var mostRead = `(coalesce(` + eventMetadataField(event.VideoFramesStatusKey) + `, '') = '` + string(event.CaptionDescribed) + `') +
	(coalesce(` + eventMetadataField(event.AudioStatusKey) + `, '') = '` + string(event.AudioTranscribed) + `') DESC`

// WatchedVideo reads the instants and hashes from the event of a copy, and the
// texts from the representations of its pictures and its sound.
func (s *Store) WatchedVideo(ctx context.Context, sha256 string) (storage.WatchedVideo, bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events
		JOIN event_entities ON event_entities.event_id = events.id AND event_entities.role = ?
		JOIN entities ON entities.id = event_entities.entity_id AND entities.type = ? AND entities.entity_key = ?
		WHERE events.source = ? AND `+eventMetadataField(event.VideoStatusKey)+` = ? ORDER BY `+mostRead+`, events.id LIMIT 1`,
		string(entity.RoleRecords), string(entity.TypeVideo), sha256, string(event.SourceFile), string(event.VideoRead))
	if err != nil {
		return storage.WatchedVideo{}, false, fmt.Errorf("find the video with hash %q: %w", sha256, err)
	}
	copies, err := collectEvents(rows)
	if err != nil || len(copies) == 0 {
		return storage.WatchedVideo{}, false, err
	}
	watched := storage.WatchedVideo{Video: copies[0].Video()}
	if watched.Speech, err = s.withTranscript(ctx, copies[0].Audio()); err != nil {
		return storage.WatchedVideo{}, false, err
	}
	for i, frame := range watched.Video.Frames {
		described, _, err := s.withImageText(ctx, frame.Image)
		if err != nil {
			return storage.WatchedVideo{}, false, err
		}
		watched.Video.Frames[i].Image = described
	}
	return watched, true, nil
}

// OutdatedVideos lists, oldest first, the videos present in their folder with a
// picture described by another model or prompt version.
func (s *Store) OutdatedVideos(ctx context.Context, model string, promptVersion int) ([]event.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+` FROM events
		WHERE events.source = ? AND coalesce(`+eventMetadataField(event.RemovedAtKey)+`, '') = '' AND events.id IN (
			SELECT event_entities.event_id FROM event_entities
			JOIN representations ON representations.entity_id = event_entities.entity_id AND representations.kind = ?
			WHERE event_entities.role = ? AND (representations.model IS NOT ? OR representations.revision IS NOT ?))
		ORDER BY events.occurred_at, events.id`,
		string(event.SourceFile), string(representation.KindDescription), string(entity.RoleVideoFrame), model, promptVersion)
	if err != nil {
		return nil, fmt.Errorf("find videos described not by %s with prompt version %d: %w", model, promptVersion, err)
	}
	return collectEvents(rows)
}
