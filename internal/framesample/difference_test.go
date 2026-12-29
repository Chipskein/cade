package framesample

import (
	"math/rand"
	"testing"

	"github.com/chipskein/cade/internal/llm"
)

const (
	screenWidth  = 1024
	screenHeight = 576
	lineHeight   = 16
	background   = 24
	ink          = 220
	fullLevel    = 255
)

func blankScreen(level byte) llm.RGBImage {
	pixels := make([]byte, screenWidth*screenHeight*rgbBytes)
	for i := range pixels {
		pixels[i] = level
	}
	return llm.RGBImage{Width: screenWidth, Height: screenHeight, Pixels: pixels}
}

func fill(screen llm.RGBImage, left, top, width, height int, level byte) {
	for y := top; y < min(top+height, screen.Height); y++ {
		for x := left; x < min(left+width, screen.Width); x++ {
			for channel := range rgbBytes {
				screen.Pixels[(y*screen.Width+x)*rgbBytes+channel] = level
			}
		}
	}
}

// typed draws lines of text-like strokes, 60 letters each, from line first on.
func typed(screen llm.RGBImage, first, lines int, seed int64) llm.RGBImage {
	random, ink := rand.New(rand.NewSource(seed)), fullLevel-screen.Pixels[len(screen.Pixels)-1]
	for line := first; line < first+lines; line++ {
		for letter := range 60 {
			fill(screen, 20+letter*8, line*lineHeight+3, 2, 10, ink)
			fill(screen, 22+letter*8, line*lineHeight+3+random.Intn(9), 4, 2, ink)
		}
	}
	return screen
}

func terminal(lines int) llm.RGBImage { return typed(blankScreen(background), 0, lines, 1) }

func differenceOf(before, after llm.RGBImage) float64 {
	was, now := gridOf(before), gridOf(after)
	return now.difference(&was)
}

// The threshold between a still screen and a new one.
func TestSmallChangesAreTheSamePicture(t *testing.T) {
	cursor := terminal(10)
	fill(cursor, 40, 10*lineHeight, 8, lineHeight, ink)
	clock := terminal(10)
	fill(clock, 980, 0, 30, 10, ink)
	noisy, random := terminal(10), rand.New(rand.NewSource(2))
	for i := range noisy.Pixels {
		noisy.Pixels[i] = byte(min(max(int(noisy.Pixels[i])+random.Intn(25)-12, 0), 255))
	}
	for name, after := range map[string]llm.RGBImage{"nothing": terminal(10), "cursor": cursor, "clock": clock, "camera noise": noisy, "one more line": terminal(11)} {
		if got := differenceOf(terminal(10), after); got >= sameShare {
			t.Errorf("%s: difference = %.4f, want under %.2f", name, got, sameShare)
		}
	}
}

func TestNewContentIsAnotherPicture(t *testing.T) {
	window := terminal(10)
	fill(window, 300, 200, 400, 200, 90)
	slide := typed(blankScreen(240), 8, 6, 3)
	cases := map[string][2]llm.RGBImage{
		"four more lines": {terminal(10), terminal(14)},
		"a window":        {terminal(10), window},
		"another slide":   {typed(blankScreen(240), 2, 12, 4), slide},
		"dark to light":   {terminal(10), slide},
	}
	for name, pair := range cases {
		if got := differenceOf(pair[0], pair[1]); got < sameShare {
			t.Errorf("%s: difference = %.4f, want at least %.2f", name, got, sameShare)
		}
	}
}

func TestATinyPictureHasAGrid(t *testing.T) {
	tiny := llm.RGBImage{Width: 1, Height: 1, Pixels: []byte{10, 10, 10}}
	if got := gridOf(tiny); got[0] != 10 {
		t.Errorf("first cell = %v, want 10", got[0])
	}
}
