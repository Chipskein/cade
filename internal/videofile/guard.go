package videofile

import (
	"errors"
	"fmt"
	"time"
)

// decodeTimeout bounds one picture, or opening a file. Real ones take
// milliseconds; whatever takes this long is a crafted file.
const decodeTimeout = 30 * time.Second

var (
	// ErrDecoderPanic is a file that made a decoder panic: a damaged one must
	// cost itself, not the run.
	ErrDecoderPanic = errors.New("the decoder gave up on the video")
	// ErrDecoderStuck is a file whose decoder did not return in time.
	ErrDecoderStuck = errors.New("the decoder took too long")
)

// guarded runs work, a call into a decoder, and turns its panic into an error.
// After ErrDecoderStuck work may still be running, so nothing it touches can be
// used again.
func guarded(limit time.Duration, work func() error) error {
	finished := make(chan error, 1)
	go func() { finished <- recovered(work) }()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case err := <-finished:
		return err
	case <-timer.C:
		return fmt.Errorf("no result after %v: %w", limit, ErrDecoderStuck)
	}
}

func recovered(work func() error) (err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("%w: %v", ErrDecoderPanic, cause)
		}
	}()
	return work()
}
