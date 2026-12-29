package event

import (
	"reflect"
	"testing"
	"time"
)

func describedFrame(at time.Duration, hash, description string) VideoFrame {
	return VideoFrame{At: at, Image: Image{SHA256: hash, Status: CaptionDescribed, Description: description, Model: "m", PromptVersion: 2}}
}

func watchedVideo() Video {
	return Video{SHA256: "v1", Status: VideoRead, Duration: 95 * time.Second, FramesStatus: CaptionDescribed,
		Frames:     []VideoFrame{describedFrame(0, "aaa", "um terminal"), describedFrame(40*time.Second, "bbb", "um gráfico")},
		PartStarts: []time.Duration{0, 40 * time.Second}}
}

func spokenAudio() Audio {
	return Audio{SHA256: "v1", Status: AudioTranscribed, Transcript: "bom dia\f\fo orçamento", PartStarts: []time.Duration{0, 30 * time.Second, 55 * time.Second}}
}

func TestVideoMetadataRoundTrips(t *testing.T) {
	want := watchedVideo()
	if got := (Event{Metadata: want.Metadata()}).Video(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if got := (Event{}).Video(); got.Status != VideoNone || got.Frames != nil {
		t.Errorf("another event = %+v", got)
	}
}

func TestTheStoreDropsTheTextOfTheFrames(t *testing.T) {
	stored := Event{Metadata: watchedVideo().Metadata()}.WithoutImageText()
	frames := stored.Video().Frames
	if len(frames) != 2 || frames[1].At != 40*time.Second || frames[1].Image.SHA256 != "bbb" {
		t.Fatalf("frames = %+v", frames)
	}
	if frames[0].Image.Description != "" || frames[0].Image.Model != "" {
		t.Errorf("the text stayed in the metadata: %+v", frames[0])
	}
}

func TestVideoTextFollowsTheVideo(t *testing.T) {
	text, starts := VideoText(watchedVideo().Frames, spokenAudio())
	want := "Imagem: um terminal\fÁudio: bom dia\fImagem: um gráfico\fÁudio: o orçamento"
	if text != want {
		t.Errorf("text = %q\nwant   %q", text, want)
	}
	if wantStarts := []time.Duration{0, 0, 40 * time.Second, 55 * time.Second}; !reflect.DeepEqual(starts, wantStarts) {
		t.Errorf("starts = %v, want %v", starts, wantStarts)
	}
}

func TestASeparatorInADescriptionDoesNotSplitIt(t *testing.T) {
	text, starts := VideoText([]VideoFrame{describedFrame(0, "aaa", "duas\fpartes")}, Audio{})
	if text != "Imagem: duas partes" || len(starts) != 1 {
		t.Errorf("text = %q, starts = %v", text, starts)
	}
}

func TestAVideoOfWhichNothingIsKnownHasNoText(t *testing.T) {
	waiting := VideoFrame{Image: Image{SHA256: "a", Status: CaptionPending}}
	if text, starts := VideoText([]VideoFrame{waiting}, Audio{Status: AudioPending}); text != "" || starts != nil {
		t.Errorf("text = %q, starts = %v", text, starts)
	}
}
