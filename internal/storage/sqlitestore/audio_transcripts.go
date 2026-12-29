package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/representation"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.AudioTranscriptIndex = (*Store)(nil)

func audioOwner(sha256 string) storage.EntityKey {
	return storage.EntityKey{Type: entity.TypeAudio, Key: sha256}
}

// representTranscript stores what was said in a transcribed audio as a
// representation of its Audio, even when nobody spoke, so it is not listened
// to again. A stored event read back has no model, and so nothing to write.
func representTranscript(ctx context.Context, tx *sql.Tx, ev event.Event) error {
	audio := ev.Audio()
	if audio.Status != event.AudioTranscribed || audio.SHA256 == "" || audio.Model == "" {
		return nil
	}
	_, err := saveRepresentation(ctx, tx, audioOwner(audio.SHA256), representation.Representation{Modality: representation.ModalityAudio,
		Kind: representation.KindTranscript, Model: audio.Model, Revision: audio.Revision, Content: audio.Transcript})
	return err
}

// transcribedAudios selects the file events whose Audio has a transcript.
const transcribedAudios = ` FROM events
	JOIN event_entities ON event_entities.event_id = events.id AND event_entities.role = ?
	JOIN entities ON entities.id = event_entities.entity_id AND entities.type = ?
	JOIN representations ON representations.entity_id = entities.id AND representations.kind = ?
	WHERE events.source = ? AND `

func transcribedAudioArguments(more ...any) []any {
	return append([]any{string(entity.RolePlays), string(entity.TypeAudio), string(representation.KindTranscript), string(event.SourceFile)}, more...)
}

// TranscribedAudio reads the instants from a transcribed copy's event and the
// text from the Audio's representation.
func (s *Store) TranscribedAudio(ctx context.Context, sha256 string) (event.Audio, bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+transcribedAudios+`entities.entity_key = ? AND `+eventMetadataField(event.AudioStatusKey)+` = ? LIMIT 1`,
		transcribedAudioArguments(sha256, string(event.AudioTranscribed))...)
	if err != nil {
		return event.Audio{}, false, fmt.Errorf("find the audio with hash %q: %w", sha256, err)
	}
	copies, err := collectEvents(rows)
	if err != nil || len(copies) == 0 {
		return event.Audio{}, false, err
	}
	audio, err := s.withTranscript(ctx, copies[0].Audio())
	return audio, err == nil, err
}

// withTranscript puts the stored transcript back into an event's audio.
func (s *Store) withTranscript(ctx context.Context, audio event.Audio) (event.Audio, error) {
	stored, err := s.RepresentationsOf(ctx, audioOwner(audio.SHA256))
	if err != nil {
		return event.Audio{}, err
	}
	for _, rep := range stored {
		if rep.Kind == representation.KindTranscript {
			audio.Transcript, audio.Model, audio.Revision = rep.Content, rep.Model, rep.Revision
		}
	}
	return audio, nil
}

// OutdatedAudios lists, oldest first, the transcribed audios present in their
// folder whose transcript another model or revision wrote.
func (s *Store) OutdatedAudios(ctx context.Context, model string, revision int) ([]event.Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+eventColumns+transcribedAudios+eventMetadataField(event.AudioStatusKey)+` = ?
		AND coalesce(`+eventMetadataField(event.RemovedAtKey)+`, '') = '' AND (representations.model IS NOT ? OR representations.revision IS NOT ?)
		ORDER BY events.occurred_at, events.id`, transcribedAudioArguments(string(event.AudioTranscribed), model, revision)...)
	if err != nil {
		return nil, fmt.Errorf("find transcripts not by %s at revision %d: %w", model, revision, err)
	}
	return collectEvents(rows)
}
