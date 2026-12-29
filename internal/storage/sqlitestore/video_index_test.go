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

func screenFrame(at time.Duration, hash, description string) event.VideoFrame {
	return event.VideoFrame{At: at, Image: event.Image{SHA256: hash, Status: event.CaptionDescribed, Description: description,
		VisibleText: "R$ 1.200", Model: "vision.gguf", PromptVersion: 2}}
}

func recordedVideo(hash string) event.Video {
	return event.Video{SHA256: hash, Status: event.VideoRead, Duration: time.Minute, FramesStatus: event.CaptionDescribed,
		Frames: []event.VideoFrame{screenFrame(0, "f1", "um terminal"), screenFrame(40*time.Second, "f2", "um gráfico")}}
}

func videoFile(path string, video event.Video, speech event.Audio) event.Event {
	modified := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	text, starts := event.VideoText(video.Frames, speech)
	video.PartStarts = starts
	metadata := event.File{Path: path, ModifiedAt: modified}.Metadata()
	maps.Copy(metadata, speech.Metadata())
	maps.Copy(metadata, video.Metadata())
	return event.Event{UID: event.StableID(event.SourceFile, path), Source: event.SourceFile, Timestamp: modified,
		Content: "reuniao.mp4\n" + text, Metadata: metadata}
}

func TestAVideoIsFoundByItsContentWithItsTexts(t *testing.T) {
	store, ctx := openTestStore(t), context.Background()
	mustSave(t, store, videoFile("/videos/reuniao.mp4", recordedVideo("v1"), spokenAudio("v1")), nil)
	found, known, err := store.WatchedVideo(ctx, "v1")
	testcheck.NoError(t, err)
	if !known || !reflect.DeepEqual(found.Video.Frames, recordedVideo("v1").Frames) {
		t.Fatalf("frames = %+v (%v)", found.Video.Frames, known)
	}
	if !reflect.DeepEqual(found.Speech, spokenAudio("v1")) {
		t.Errorf("speech = %+v", found.Speech)
	}
	if _, known, err := store.WatchedVideo(ctx, "other"); err != nil || known {
		t.Errorf("unknown hash: %v, %v", known, err)
	}
}

func TestAnUnreadableVideoIsNotReused(t *testing.T) {
	store := openTestStore(t)
	broken := event.Video{SHA256: "v1", Status: event.VideoUnreadable}
	mustSave(t, store, videoFile("/videos/ruim.mp4", broken, event.Audio{}), nil)
	if _, known, err := store.WatchedVideo(context.Background(), "v1"); err != nil || known {
		t.Errorf("an unreadable video has nothing to reuse: %v, %v", known, err)
	}
}

func TestAVideoEventKeepsNoTextOfItsFrames(t *testing.T) {
	store, ctx := openTestStore(t), context.Background()
	ev := videoFile("/videos/reuniao.mp4", recordedVideo("v1"), event.Audio{})
	mustSave(t, store, ev, nil)
	kept, _, err := store.StoredEvent(ctx, ev.UID)
	testcheck.NoError(t, err)
	frames := kept.Video().Frames
	if len(frames) != 2 || frames[1].At != 40*time.Second || frames[1].Image.Description != "" {
		t.Errorf("expected only instants and hashes, got %+v", frames)
	}
}

func TestOutdatedVideosAreThoseWithAFrameOfAnotherModelOrPrompt(t *testing.T) {
	store := openTestStore(t)
	mustSave(t, store, videoFile("/videos/a.mp4", recordedVideo("v1"), event.Audio{}), nil)
	for _, test := range []struct {
		model  string
		prompt int
		want   int
	}{{"vision.gguf", 2, 0}, {"other.gguf", 2, 1}, {"vision.gguf", 3, 1}} {
		outdated, err := store.OutdatedVideos(context.Background(), test.model, test.prompt)
		testcheck.NoError(t, err)
		if len(outdated) != test.want {
			t.Errorf("%s at prompt %d: expected %d outdated, got %d", test.model, test.prompt, test.want, len(outdated))
		}
	}
}

func TestAWaitingCopyDoesNotHideAVideoAlreadyRead(t *testing.T) {
	store := openTestStore(t)
	waiting := event.Video{SHA256: "v1", Status: event.VideoRead, FramesStatus: event.CaptionPending}
	mustSave(t, store, videoFile("/videos/a.mp4", waiting, event.Audio{}), nil)
	mustSave(t, store, videoFile("/videos/b.mp4", recordedVideo("v1"), spokenAudio("v1")), nil)
	found, known, err := store.WatchedVideo(context.Background(), "v1")
	if err != nil || !known || len(found.Video.Frames) != 2 || found.Speech.Transcript == "" {
		t.Errorf("expected the copy that was read, got %+v (%v, %v)", found, known, err)
	}
}
