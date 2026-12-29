package sqlitestore

import (
	"context"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testcheck"
)

func countEntities(t *testing.T, store *Store) int {
	t.Helper()
	var count int
	testcheck.NoError(t, store.db.QueryRow(`SELECT count(*) FROM entities`).Scan(&count))
	return count
}

// PRIVACY: forgetting a video leaves nothing of what it showed or of what was
// said in it, unless another file holds the same video.
func TestForgetRemovesWhatWasReadFromAVideoWithItsLastFile(t *testing.T) {
	store, ctx := openTestStore(t), context.Background()
	first := videoFile("/videos/a.mp4", recordedVideo("v1"), spokenAudio("v1"))
	mustSave(t, store, first, nil)
	mustSave(t, store, videoFile("/videos/b.mp4", recordedVideo("v1"), spokenAudio("v1")), nil)
	before := countTranscripts(t, store)
	_, err := store.DeleteEvent(ctx, first.UID)
	testcheck.NoError(t, err)
	if left := countTranscripts(t, store); left != before {
		t.Fatalf("the other copy still holds the video, expected %d representations, got %d", before, left)
	}
	_, err = store.DeleteSource(ctx, event.SourceFile)
	testcheck.NoError(t, err)
	if texts, entities := countTranscripts(t, store), countEntities(t, store); texts != 0 || entities != 0 {
		t.Fatalf("expected nothing left, got %d representations and %d entities", texts, entities)
	}
}
