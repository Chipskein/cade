package videofile

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
)

// Reader opens a video file.
type Reader interface {
	// Open reads size bytes from file as they are needed: a video does not fit
	// in memory, so file must stay open while the Video is used.
	Open(file io.ReaderAt, size int64) (Video, error)
}

// Video is an open video file.
type Video interface {
	// Duration is about how long the video is.
	Duration() time.Duration
	// Frames visits one picture for each stretch of length every, in order. A
	// damaged picture is skipped; an error is a video of which none could be
	// read, a cancelled ctx, or what visit returned.
	Frames(ctx context.Context, every time.Duration, visit func(Frame) error) error
	// Soundtrack opens the sound from the start, or ErrNoSound.
	Soundtrack() (audiofile.Stream, error)
}

// DecoderReader is the Reader of the program.
type DecoderReader struct{}

var _ Reader = DecoderReader{}

// Open finds the format of file by its first bytes.
//
//	video, err := videofile.DecoderReader{}.Open(file, info.Size())
func (DecoderReader) Open(file io.ReaderAt, size int64) (Video, error) {
	opened := &openVideo{now: time.Now}
	err := guarded(decodeTimeout, func() (err error) {
		if opened.container, err = openContainer(file, size); err != nil {
			return err
		}
		opened.length = opened.container.duration()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return opened, nil
}

type openVideo struct {
	container container
	length    time.Duration
	now       func() time.Time
}

func (v *openVideo) Duration() time.Duration { return v.length }

func (v *openVideo) Frames(ctx context.Context, every time.Duration, visit func(Frame) error) error {
	if every <= 0 {
		return fmt.Errorf("one picture every %v, expected a positive time", every)
	}
	if v.container.pictures == nil {
		return nil
	}
	known, err := codecNamed(v.container.pictures.codec)
	if err != nil {
		return err
	}
	walk := newFrameWalk(v.container.pictures.samples, known, v.length, v.now)
	for target := time.Duration(0); target <= v.length; target += every {
		if err := ctx.Err(); err != nil {
			return err
		}
		frame, found := walk.frameAt(target)
		if walk.stuck {
			break
		}
		if !found {
			continue
		}
		frame.Image = turned(frame.Image, v.container.turns)
		if err := visit(frame); err != nil {
			return err
		}
	}
	return walk.outcome()
}
