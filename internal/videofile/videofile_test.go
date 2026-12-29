package videofile

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The colors of the fixtures, in order (testdata/generate.sh).
var (
	red   = color.RGBA{R: 255, A: 255}
	green = color.RGBA{G: 255, A: 255}
	blue  = color.RGBA{B: 255, A: 255}
)

// colorSlack is what 8-bit video coding may change in a plain color.
const colorSlack = 12

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func openFixture(t *testing.T, name string) container {
	t.Helper()
	raw := readFixture(t, name)
	opened, err := openContainer(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	return opened
}

func assertColor(t *testing.T, picture *image.RGBA, want color.RGBA) {
	t.Helper()
	center := picture.RGBAAt(picture.Bounds().Dx()/2, picture.Bounds().Dy()/2)
	for _, pair := range [][2]uint8{{center.R, want.R}, {center.G, want.G}, {center.B, want.B}} {
		if difference := int(pair[0]) - int(pair[1]); difference > colorSlack || difference < -colorSlack {
			t.Errorf("center = %v, want about %v", center, want)
			return
		}
	}
}

// assertThreeColors decodes the fixture from start to end and checks the
// picture at the middle of each color, each lasting `each`.
func assertThreeColors(t *testing.T, name string, each time.Duration) {
	t.Helper()
	opened := openFixture(t, name)
	known, err := codecNamed(opened.pictures.codec)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := known.open(run{samples: opened.pictures.samples, count: opened.pictures.Len()})
	if err != nil {
		t.Fatal(err)
	}
	wanted := []color.RGBA{red, green, blue}
	for len(wanted) > 0 {
		decoded, at, err := shown.next()
		if err != nil {
			t.Fatalf("%s: %d colors not seen: %v", name, len(wanted), err)
		}
		if at >= time.Duration(3-len(wanted))*each+each/2 {
			rgba := decoded.toRGBA()
			if rgba.Bounds().Dx() != 160 || rgba.Bounds().Dy() != 120 {
				t.Errorf("%s: size = %v, want 160x120", name, rgba.Bounds())
			}
			assertColor(t, rgba, wanted[0])
			wanted = wanted[1:]
		}
		decoded.release()
	}
}

func TestIsVideo(t *testing.T) {
	for path, want := range map[string]bool{"/a/Reuniao.MP4": true, "tela.webm": true, "b.mkv": true, "c.mov": true, "voz.m4a": false, "mp4": false} {
		if got := IsVideo(path); got != want {
			t.Errorf("IsVideo(%q) = %v", path, got)
		}
	}
}

func TestH264PicturesHaveTheirColorsInOrder(t *testing.T) {
	assertThreeColors(t, "h264.mp4", 4*time.Second)
}

func TestOneKeySampleDecodesAlone(t *testing.T) {
	pictures := openFixture(t, "h264.mp4").pictures
	// A key every 2 s at 5 pictures a second: sample 20 starts the green.
	shown, err := openH264(run{samples: pictures.samples, first: 20, count: 1})
	if err != nil {
		t.Fatal(err)
	}
	decoded, at, err := shown.next()
	if err != nil || at != 4*time.Second {
		t.Fatalf("at = %v, err = %v", at, err)
	}
	assertColor(t, decoded.toRGBA(), green)
	if _, _, err := shown.next(); !errors.Is(err, io.EOF) {
		t.Errorf("after the only picture: %v, want io.EOF", err)
	}
}

func TestContainerHasBothTracksAndItsDuration(t *testing.T) {
	opened := openFixture(t, "h264.mp4")
	if opened.pictures.codec != "avc1" || opened.sound.codec != "mp4a" {
		t.Errorf("codecs = %q and %q", opened.pictures.codec, opened.sound.codec)
	}
	if got := opened.duration(); got < 11*time.Second || got > 12*time.Second {
		t.Errorf("duration = %v, want just under 12s", got)
	}
}

func TestOtherFilesAreRefused(t *testing.T) {
	for name, raw := range map[string][]byte{"empty": nil, "short": []byte("abc"), "text": []byte("isto não é um vídeo"), "header only": []byte("\x00\x00\x00\x08ftyp")} {
		if _, err := openContainer(bytes.NewReader(raw), int64(len(raw))); err == nil {
			t.Errorf("%s: opened", name)
		}
	}
	if _, err := codecNamed("mjpa"); !errors.Is(err, ErrUnsupportedCodec) {
		t.Errorf("unknown codec: %v", err)
	}
}

func TestASampleTooLargeIsNotRead(t *testing.T) {
	oversized := run{samples: hugeSamples{}, count: 1}
	if _, _, err := oversized.SampleData(0, nil); err == nil {
		t.Error("read a sample over the limit")
	}
}

// hugeSamples declares one sample over the limit, and fails the test's process
// if it is read.
type hugeSamples struct{}

func (hugeSamples) Len() int                             { return 1 }
func (hugeSamples) SampleTime(int) (time.Duration, bool) { return 0, true }
func (hugeSamples) sampleBytes(int) int                  { return maxSampleBytes + 1 }
func (hugeSamples) SampleData(int, []byte) ([]byte, []byte, error) {
	panic("read a sample over the limit")
}
