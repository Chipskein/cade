package retrievalsuite

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest/filesource"
)

// WatchedVideos is what the models read from the videos of testdata/video, by
// file name, kept in the repository like Transcripts;
// TestShippedVideosWithModels checks it against them (#60).
type WatchedVideos map[string]WatchedVideo

// WatchedVideo is one video, as the models saw and heard it.
type WatchedVideo struct {
	Model  string         `json:"model"`
	Prompt int            `json:"prompt"`
	Frames []WatchedFrame `json:"frames"`
	Speech Transcript     `json:"speech"`
}

// WatchedFrame is what is on the screen at AtMS.
type WatchedFrame struct {
	AtMS        int64  `json:"at_ms"`
	Description string `json:"description"`
	VisibleText string `json:"visible_text"`
}

// LoadVideos reads testdata/queries/videos.json.
//
//	videos, err := retrievalsuite.LoadVideos(file)
func LoadVideos(reader io.Reader) (WatchedVideos, error) {
	var videos WatchedVideos
	if err := json.NewDecoder(reader).Decode(&videos); err != nil {
		return nil, fmt.Errorf("decode videos, expected {file: {model, prompt, frames, speech}}: %w", err)
	}
	return videos, nil
}

func (w WatchedVideo) frames() []event.VideoFrame {
	frames := make([]event.VideoFrame, len(w.Frames))
	for index, frame := range w.Frames {
		frames[index] = event.VideoFrame{At: time.Duration(frame.AtMS) * time.Millisecond, Image: event.Image{Status: event.CaptionDescribed,
			Model: w.Model, PromptVersion: w.Prompt, Description: frame.Description, VisibleText: frame.VisibleText}}
	}
	return frames
}

// reading is w as ingestion would leave it in the file's event.
func (w WatchedVideo) reading() (text string, metadata event.Metadata) {
	speech := w.Speech.audio()
	text, starts := event.VideoText(w.frames(), speech)
	metadata = speech.Metadata()
	maps.Copy(metadata, event.Video{Status: event.VideoRead, FramesStatus: event.CaptionDescribed, PartStarts: starts}.Metadata())
	return text, metadata
}

// FillVideos gives the events naming a video fixture what was read from it, as
// the file collector does.
//
//	err := corpus.FillVideos(videos)
func (c *Corpus) FillVideos(videos WatchedVideos) error {
	for i := range c.Events {
		corpusEvent := &c.Events[i]
		if corpusEvent.Video == "" {
			continue
		}
		path := (event.Event{Metadata: corpusEvent.Metadata}).File().Path
		video, known := videos[corpusEvent.Video]
		if corpusEvent.Source != event.SourceFile || path == "" || !known {
			return fmt.Errorf("corpus event %q: video %q on a %s event at %q, expected a file event with metadata.path and a stored reading",
				corpusEvent.ID, corpusEvent.Video, corpusEvent.Source, path)
		}
		text, read := video.reading()
		metadata := maps.Clone(corpusEvent.Metadata)
		maps.Copy(metadata, read)
		corpusEvent.Content, corpusEvent.Metadata = filesource.EventContent(path, text), metadata
	}
	return nil
}
