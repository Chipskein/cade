package videofile

import (
	"testing"
	"time"
)

func TestVP8AndVP9PicturesHaveTheirColorsInOrder(t *testing.T) {
	for _, name := range []string{"vp8.webm", "vp9.webm"} {
		assertThreeColors(t, name, 4*time.Second)
	}
}

func TestAnEmptyVP8SampleShowsNothing(t *testing.T) {
	shown, err := openVP8(run{samples: hugeSamples{}, count: 0})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := shown.(*samplePictures).decode(nil); err != nil || len(got) != 0 {
		t.Errorf("got %d pictures, %v", len(got), err)
	}
}
