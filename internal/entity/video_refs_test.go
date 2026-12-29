package entity

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
)

func TestAVideoRefersToItsFramesAndItsSound(t *testing.T) {
	frame := func(seconds int, hash string) event.VideoFrame {
		return event.VideoFrame{At: time.Duration(seconds) * time.Second, Image: event.Image{SHA256: hash}}
	}
	metadata := event.File{Path: "/videos/reuniao.mp4"}.Metadata()
	maps.Copy(metadata, event.Video{SHA256: "v1", Status: event.VideoRead, Frames: []event.VideoFrame{frame(0, "aaa"), frame(195, "bbb"), frame(300, "aaa")}}.Metadata())
	maps.Copy(metadata, event.Audio{SHA256: "v1", Status: event.AudioTranscribed}.Metadata())
	want := []Ref{
		{Type: TypeFile, Key: "/videos/reuniao.mp4", Name: "reuniao.mp4", Role: RoleSubject},
		{Type: TypeAudio, Key: "v1", Name: "reuniao.mp4", Role: RolePlays},
		{Type: TypeVideo, Key: "v1", Name: "reuniao.mp4", Role: RoleRecords},
		{Type: TypeImage, Key: "aaa", Name: "reuniao.mp4, 0s", Role: RoleVideoFrame},
		{Type: TypeImage, Key: "bbb", Name: "reuniao.mp4, 3m15s", Role: RoleVideoFrame},
	}
	if got := RefsOf(event.Event{Source: event.SourceFile, Metadata: metadata}); !slices.Equal(got, want) {
		t.Errorf("refs = %+v\nwant   %+v", got, want)
	}
}
