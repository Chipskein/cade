package videofile

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"testing"
	"time"
)

func openVideoFixture(t *testing.T, name string) *openVideo {
	t.Helper()
	raw := readFixture(t, name)
	opened, err := DecoderReader{}.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	return opened.(*openVideo)
}

func framesOf(t *testing.T, video Video, every time.Duration) []Frame {
	t.Helper()
	var frames []Frame
	err := video.Frames(context.Background(), every, func(frame Frame) error {
		frames = append(frames, frame)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return frames
}

func TestFramesAreTheKeyPictures(t *testing.T) {
	frames := framesOf(t, openVideoFixture(t, "h264.mp4"), 5*time.Second)
	wanted := []struct {
		at    time.Duration
		color color.RGBA
	}{{0, red}, {4 * time.Second, green}, {10 * time.Second, blue}}
	if len(frames) != len(wanted) {
		t.Fatalf("%d frames, want %d", len(frames), len(wanted))
	}
	for i, want := range wanted {
		if frames[i].At != want.at {
			t.Errorf("frame %d at %v, want %v", i, frames[i].At, want.at)
		}
		assertColor(t, frames[i].Image, want.color)
	}
}

func TestAKeyPictureIsGivenOnce(t *testing.T) {
	if frames := framesOf(t, openVideoFixture(t, "h264.mp4"), 500*time.Millisecond); len(frames) != 6 {
		t.Errorf("%d frames, want the 6 key pictures", len(frames))
	}
}

// One key picture in 42 s: the changes after it are still seen.
func TestASparseVideoIsDecodedInSequence(t *testing.T) {
	frames := framesOf(t, openVideoFixture(t, "sparse.mp4"), 20*time.Second)
	if len(frames) != 3 {
		t.Fatalf("%d frames, want 3", len(frames))
	}
	for i, want := range []color.RGBA{red, green, blue} {
		assertColor(t, frames[i].Image, want)
	}
}

func TestDecodingInSequenceStopsAtItsShareOfTheLength(t *testing.T) {
	video := openVideoFixture(t, "sparse.mp4")
	clock := time.Unix(0, 0)
	video.now = func() time.Time { clock = clock.Add(15 * time.Second); return clock }
	if frames := framesOf(t, video, 10*time.Second); len(frames) != 2 {
		t.Errorf("%d frames, want 2: each costs 15 s and half of 42 s may be spent", len(frames))
	}
}

func TestFramesStopsWithItsVisitorAndItsContext(t *testing.T) {
	video := openVideoFixture(t, "h264.mp4")
	enough := errors.New("enough")
	if err := video.Frames(context.Background(), time.Second, func(Frame) error { return enough }); !errors.Is(err, enough) {
		t.Errorf("visitor's error = %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := video.Frames(cancelled, time.Second, func(Frame) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled = %v", err)
	}
	if err := video.Frames(context.Background(), 0, nil); err == nil {
		t.Error("accepted one picture every 0 s")
	}
}

func TestAnUnsupportedCodecIsAnError(t *testing.T) {
	video := openVideoFixture(t, "h264.mp4")
	video.container.pictures.codec = "mjpa"
	if err := video.Frames(context.Background(), time.Second, nil); !errors.Is(err, ErrUnsupportedCodec) {
		t.Errorf("error = %v", err)
	}
}
