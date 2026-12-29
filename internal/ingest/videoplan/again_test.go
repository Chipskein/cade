package videoplan

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/rootfs"
	"github.com/chipskein/cade/internal/testfakes"
)

func rootWith(raw string) fstest.MapFS {
	return fstest.MapFS{rootfs.Name(planRoot + "/a.mp4"): videoOf(raw)}
}

// watchedByOldModels is a stored video with both tracks.
func watchedByOldModels(t *testing.T) event.Event {
	t.Helper()
	hash, err := hashOf(context.Background(), rootWith(meeting), rootfs.Name(planRoot+"/a.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	old := event.VideoFrame{At: time.Second, Image: event.Image{SHA256: "f1", Description: "antiga", Model: "antigo.gguf"}}
	stored := storedVideo(planTime, event.Video{SHA256: hash, Status: event.VideoRead, FramesStatus: event.CaptionDescribed, Frames: []event.VideoFrame{old}})
	for key, value := range (event.Audio{SHA256: hash, Status: event.AudioTranscribed, Transcript: "fala antiga", PartStarts: []time.Duration{0}}).Metadata() {
		stored.Metadata[key] = value
	}
	return stored
}

func TestAgainReadsOneTrackAndKeepsTheOther(t *testing.T) {
	world, listener := speakingWorld(&testfakes.FakeTranscriber{Replies: []string{"fala nova"}})
	stored := watchedByOldModels(t)
	world.store.Events = append(world.store.Events, stored)
	frames, ok, err := world.planner.Again(context.Background(), rootWith(meeting), stored, world.planner.Frames(world.describer))
	if err != nil || !ok || frames.Content != "a.mp4\nImagem: Um terminal.\fÁudio: fala antiga\fImagem: Um terminal.\fImagem: Um terminal." {
		t.Errorf("pictures again = %q (%v, %v)", frames.Content, ok, err)
	}
	speech, ok, err := world.planner.Again(context.Background(), rootWith(meeting), stored, world.planner.Speech(listener))
	if err != nil || !ok || speech.Content != "a.mp4\nÁudio: fala nova\fImagem: antiga" || speech.Audio().Model != "asr.gguf" {
		t.Errorf("speech again = %q (%v, %v)", speech.Content, ok, err)
	}
	if stored.Video().Frames[0].Image.Description != "antiga" {
		t.Error("the stored event was changed in place")
	}
}

func TestAgainKeepsAGoneChangedOrTooLongVideo(t *testing.T) {
	stored := watchedByOldModels(t)
	for name, files := range map[string]fstest.MapFS{"gone": {}, "changed": rootWith(otherMeeting), "too long": rootWith(meeting)} {
		world := newPlanWorld()
		world.planner.settings.MaxDuration = time.Second
		if _, ok, err := world.planner.Again(context.Background(), files, stored, world.planner.Frames(world.describer)); ok || err != nil || world.loads != 0 {
			t.Errorf("%s: ok = %v, err = %v, %d loads", name, ok, err, world.loads)
		}
	}
}

func TestAgainStopsAtAModelFailure(t *testing.T) {
	world := newPlanWorld()
	world.vision.FailWith = errors.New("out of memory")
	if _, _, err := world.planner.Again(context.Background(), rootWith(meeting), watchedByOldModels(t), world.planner.Frames(world.describer)); !errors.Is(err, world.vision.FailWith) {
		t.Errorf("error = %v", err)
	}
}
