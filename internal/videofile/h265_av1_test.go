package videofile

import (
	"testing"
	"time"
)

func TestH265AndAV1PicturesHaveTheirColorsInOrder(t *testing.T) {
	for _, name := range []string{"h265-10bit.mp4", "av1.webm"} {
		assertThreeColors(t, name, 4*time.Second)
	}
}

func TestCroppedStartsAtTheVisibleCorner(t *testing.T) {
	plane := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8}
	if got := cropped(plane, 3, 1, 1); got[0] != 4 {
		t.Errorf("starts at %d, want 4", got[0])
	}
	if cropped(nil, 3, 1, 1) != nil {
		t.Error("a missing plane was cropped")
	}
}
