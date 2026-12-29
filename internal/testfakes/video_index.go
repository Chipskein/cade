package testfakes

import (
	"context"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

var _ storage.VideoIndex = (*FakeEventStore)(nil)

// WatchedVideo returns the first video read with this hash, with the text it
// still has in its metadata.
func (f *FakeEventStore) WatchedVideo(_ context.Context, sha256 string) (storage.WatchedVideo, bool, error) {
	for _, ev := range f.Events {
		if video := ev.Video(); video.SHA256 == sha256 && video.Status == event.VideoRead {
			return storage.WatchedVideo{Video: video, Speech: ev.Audio()}, true, f.FailWith
		}
	}
	return storage.WatchedVideo{}, false, f.FailWith
}

// OutdatedVideos lists the present videos with a picture whose model or prompt
// version differs.
func (f *FakeEventStore) OutdatedVideos(_ context.Context, model string, promptVersion int) ([]event.Event, error) {
	var outdated []event.Event
	for _, ev := range f.Events {
		if ev.File().RemovedAt.IsZero() && hasOutdatedFrame(ev.Video(), model, promptVersion) {
			outdated = append(outdated, ev)
		}
	}
	return outdated, f.FailWith
}

func hasOutdatedFrame(video event.Video, model string, promptVersion int) bool {
	for _, frame := range video.Frames {
		if frame.Image.Model != model || frame.Image.PromptVersion != promptVersion {
			return true
		}
	}
	return false
}
