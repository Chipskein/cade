package ingest

import (
	"maps"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
)

// videoState is a video as one run left it.
type videoState struct {
	status event.VideoStatus
	frames event.CaptionStatus
	speech event.AudioStatus
}

func videoVersion(modified time.Time, state videoState) event.Event {
	metadata := event.File{Path: "/videos/a.mp4", ModifiedAt: modified}.Metadata()
	if state.speech != event.AudioNone {
		maps.Copy(metadata, event.Audio{SHA256: "v1", Status: state.speech}.Metadata())
	}
	if state.status != event.VideoNone {
		maps.Copy(metadata, event.Video{SHA256: "v1", Status: state.status, FramesStatus: state.frames}.Metadata())
	}
	return event.Event{Source: event.SourceFile, Metadata: metadata}
}

func TestAnUnchangedVideoIsReplacedOnlyWhenMoreOfItWasRead(t *testing.T) {
	var (
		nameOnly   = videoState{}
		waiting    = videoState{event.VideoRead, event.CaptionPending, event.AudioPending}
		framesOnly = videoState{event.VideoRead, event.CaptionDescribed, event.AudioNone}
		framesWait = videoState{event.VideoRead, event.CaptionDescribed, event.AudioPending}
		speechOnly = videoState{event.VideoRead, event.CaptionNone, event.AudioTranscribed}
		whole      = videoState{event.VideoRead, event.CaptionDescribed, event.AudioTranscribed}
		unreadable = videoState{status: event.VideoUnreadable}
	)
	cases := map[string]struct {
		stored, incoming videoState
		want             bool
	}{
		"name only, now waiting":          {nameOnly, waiting, true},
		"name only, still":                {nameOnly, nameOnly, false},
		"waiting, still":                  {waiting, waiting, false},
		"waiting, now with pictures":      {waiting, framesOnly, true},
		"waiting, now unreadable":         {waiting, unreadable, true},
		"pictures, now with speech":       {framesOnly, whole, true},
		"pictures, speech now waits":      {framesOnly, framesWait, false},
		"speech must not cost pictures":   {framesOnly, speechOnly, false},
		"a lower limit loses nothing":     {whole, unreadable, false},
		"whole, video turned off":         {whole, nameOnly, false},
		"unreadable, now read":            {unreadable, whole, false},
		"pictures, unreadable sound":      {framesWait, videoState{event.VideoRead, event.CaptionDescribed, event.AudioUnreadable}, true},
		"speech kept, pictures now there": {speechOnly, whole, true},
	}
	modified := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	for name, test := range cases {
		if got := Replaces(videoVersion(modified, test.incoming), videoVersion(modified, test.stored)); got != test.want {
			t.Errorf("%s: replaces = %v, want %v", name, got, test.want)
		}
	}
	if !Replaces(videoVersion(modified.Add(time.Hour), nameOnly), videoVersion(modified, whole)) {
		t.Error("a newer file replaces what was stored")
	}
}
