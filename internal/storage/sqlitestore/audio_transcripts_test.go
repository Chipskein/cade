package sqlitestore

import (
	"context"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testcheck"
)

func spokenAudio(hash string) event.Audio {
	return event.Audio{SHA256: hash, Status: event.AudioTranscribed, Duration: time.Minute, PartStarts: []time.Duration{0, 28 * time.Second},
		Model: "asr.gguf", Revision: 1, Transcript: "bom dia\fo deploy é sexta"}
}

func audioFile(path string, audio event.Audio) event.Event {
	modified := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	metadata := event.File{Path: path, ModifiedAt: modified}.Metadata()
	maps.Copy(metadata, audio.Metadata())
	return event.Event{UID: event.StableID(event.SourceFile, path), Source: event.SourceFile, Timestamp: modified,
		Content: "reuniao.m4a\n" + audio.SearchableText(), Metadata: metadata}
}

func countTranscripts(t *testing.T, store *Store) int {
	t.Helper()
	var count int
	testcheck.NoError(t, store.db.QueryRow(`SELECT count(*) FROM representations`).Scan(&count))
	return count
}

func TestATranscriptIsFoundByTheAudioAndLeavesTheEvent(t *testing.T) {
	store, ctx := openTestStore(t), context.Background()
	ev := audioFile("/voz/reuniao.m4a", spokenAudio("a1"))
	mustSave(t, store, ev, nil)
	found, known, err := store.TranscribedAudio(ctx, "a1")
	testcheck.NoError(t, err)
	if !known || !reflect.DeepEqual(found, spokenAudio("a1")) {
		t.Fatalf("expected %+v, got %+v (%v)", spokenAudio("a1"), found, known)
	}
	kept, _, err := store.StoredEvent(ctx, ev.UID)
	testcheck.NoError(t, err)
	if audio := kept.Audio(); audio.Transcript != "" || audio.Model != "" || len(audio.PartStarts) != 2 {
		t.Errorf("expected the event to keep only the instants, got %+v", audio)
	}
	if _, known, err := store.TranscribedAudio(ctx, "other"); err != nil || known {
		t.Errorf("unknown hash: %v, %v", known, err)
	}
}

func TestASilentAudioIsRememberedAsTranscribed(t *testing.T) {
	store := openTestStore(t)
	silent := spokenAudio("a1")
	silent.Transcript = ""
	mustSave(t, store, audioFile("/voz/ruido.wav", silent), nil)
	if _, known, err := store.TranscribedAudio(context.Background(), "a1"); err != nil || !known {
		t.Fatalf("expected the silent audio to be known: %v, %v", known, err)
	}
}

func TestAWaitingCopyDoesNotHideTheTranscript(t *testing.T) {
	store := openTestStore(t)
	mustSave(t, store, audioFile("/voz/a.m4a", event.Audio{SHA256: "a1", Status: event.AudioPending}), nil)
	if _, known, err := store.TranscribedAudio(context.Background(), "a1"); err != nil || known {
		t.Fatalf("a waiting audio has no transcript: %v, %v", known, err)
	}
	mustSave(t, store, audioFile("/voz/b.m4a", spokenAudio("a1")), nil)
	if audio, known, err := store.TranscribedAudio(context.Background(), "a1"); err != nil || !known || len(audio.PartStarts) != 2 {
		t.Fatalf("expected the instants of the transcribed copy, got %+v (%v, %v)", audio, known, err)
	}
}

func TestOutdatedAudiosAreThoseOfAnotherModelOrRevision(t *testing.T) {
	store := openTestStore(t)
	mustSave(t, store, audioFile("/voz/a.m4a", spokenAudio("a1")), nil)
	for _, test := range []struct {
		model    string
		revision int
		want     int
	}{{"asr.gguf", 1, 0}, {"other.gguf", 1, 1}, {"asr.gguf", 2, 1}} {
		outdated, err := store.OutdatedAudios(context.Background(), test.model, test.revision)
		testcheck.NoError(t, err)
		if len(outdated) != test.want {
			t.Errorf("%s at revision %d: expected %d outdated, got %d", test.model, test.revision, test.want, len(outdated))
		}
	}
}

func TestUpdatingAnAudioReplacesItsTranscript(t *testing.T) {
	store, ctx := openTestStore(t), context.Background()
	ev := audioFile("/voz/a.m4a", spokenAudio("a1"))
	mustSave(t, store, ev, nil)
	again := spokenAudio("a1")
	again.Model, again.Transcript = "other.gguf", "boa tarde\fo deploy é sexta"
	testcheck.NoError(t, store.UpdateEvent(ctx, audioFile("/voz/a.m4a", again), nil))
	found, _, err := store.TranscribedAudio(ctx, "a1")
	testcheck.NoError(t, err)
	if found.Model != "other.gguf" || found.Transcript != again.Transcript || countTranscripts(t, store) != 1 {
		t.Fatalf("expected one transcript, by the other model, got %+v", found)
	}
}

// PRIVACY: forgetting an audio leaves nothing of what was said in it, unless
// another file holds the same audio.
func TestForgetRemovesTheTranscriptWithItsLastFile(t *testing.T) {
	store, ctx := openTestStore(t), context.Background()
	first, second := audioFile("/voz/a.m4a", spokenAudio("a1")), audioFile("/voz/b.m4a", spokenAudio("a1"))
	mustSave(t, store, first, nil)
	mustSave(t, store, second, nil)
	_, err := store.DeleteEvent(ctx, first.UID)
	testcheck.NoError(t, err)
	if countTranscripts(t, store) != 1 {
		t.Fatal("the other copy still holds the audio, expected its transcript kept")
	}
	_, err = store.DeleteSource(ctx, event.SourceFile)
	testcheck.NoError(t, err)
	if left := countTranscripts(t, store); left != 0 {
		t.Fatalf("expected no transcript left, got %d", left)
	}
}
