package videofile

import (
	"bytes"
	"image"
	"testing"
	"time"
)

// The fixture is the 160x120 one, marked to be turned by its container.
func TestAPhoneVideoIsTurnedUpright(t *testing.T) {
	frames := framesOf(t, openVideoFixture(t, "rotated.mp4"), time.Minute)
	if len(frames) != 1 {
		t.Fatalf("%d frames, want 1", len(frames))
	}
	if size := frames[0].Image.Bounds(); size.Dx() != 120 || size.Dy() != 160 {
		t.Errorf("size = %v, want 120x160", size)
	}
	assertColor(t, frames[0].Image, red)
}

func TestTurnsAreReadFromTheTracksHeader(t *testing.T) {
	for name, want := range map[string]quarterTurns{"rotated.mp4": 1, "h264.mp4": 0} {
		raw := readFixture(t, name)
		if got := mp4Turns(bytes.NewReader(raw), int64(len(raw)), 1); got != want {
			t.Errorf("%s = %d turns, want %d", name, got, want)
		}
		if got := mp4Turns(bytes.NewReader(raw), int64(len(raw)), 99); got != 0 {
			t.Errorf("%s: a missing track is turned %d times", name, got)
		}
	}
}

func TestTurnedMovesTheCorners(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 3, 2))
	picture.SetRGBA(0, 0, red)
	corners := map[quarterTurns]image.Point{0: {0, 0}, 1: {1, 0}, 2: {2, 1}, 3: {0, 2}}
	for turns, want := range corners {
		if got := turned(picture, turns).RGBAAt(want.X, want.Y); got != red {
			t.Errorf("%d turns: %v holds %v, want red", turns, want, got)
		}
	}
}

func TestBoxesStopAtOneThatDoesNotFit(t *testing.T) {
	raw := []byte("\x00\x00\x00\x08moov\x00\x00\x00\x03moov\x7f\xff\xff\xffmoov")
	if got := boxesNamed(bytes.NewReader(raw), span{0, int64(len(raw))}, "moov"); len(got) != 1 {
		t.Errorf("%d boxes, want the one before the damage", len(got))
	}
}
