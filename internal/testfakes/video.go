package testfakes

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/videofile"
)

// FakeVideo shows Shots, whatever stretch is asked for, and plays Sound; nil
// is a video without sound.
type FakeVideo struct {
	Length   time.Duration
	Shots    []videofile.Frame
	Sound    func() audiofile.Stream
	FailWith error
}

var _ videofile.Video = (*FakeVideo)(nil)

func (f *FakeVideo) Duration() time.Duration { return f.Length }

func (f *FakeVideo) Frames(ctx context.Context, _ time.Duration, visit func(videofile.Frame) error) error {
	for _, shot := range f.Shots {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := visit(shot); err != nil {
			return err
		}
	}
	return f.FailWith
}

func (f *FakeVideo) Soundtrack() (audiofile.Stream, error) {
	if f.Sound == nil {
		return nil, videofile.ErrNoSound
	}
	return f.Sound(), nil
}

// FakeVideoReader opens the video of Videos whose key is the file's content;
// any other file is not a video.
type FakeVideoReader struct {
	Videos map[string]*FakeVideo
	Opened int
}

var _ videofile.Reader = (*FakeVideoReader)(nil)

func (f *FakeVideoReader) Open(file io.ReaderAt, size int64) (videofile.Video, error) {
	f.Opened++
	content, err := io.ReadAll(io.NewSectionReader(file, 0, size))
	if err != nil {
		return nil, err
	}
	video, known := f.Videos[string(content)]
	if !known {
		return nil, fmt.Errorf("fake video %q: %w", content, videofile.ErrUnknownFormat)
	}
	return video, nil
}
