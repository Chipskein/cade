package videofile

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/llm"
)

func playedSeconds(t *testing.T, stream audiofile.Stream) (seconds, loudest float64) {
	t.Helper()
	defer stream.Close()
	block, total := make([]float32, 1000), 0
	for {
		count, err := stream.Read(block)
		for _, sample := range block[:count] {
			loudest = max(loudest, float64(sample))
		}
		total += count
		if errors.Is(err, io.EOF) {
			return float64(total) / llm.AudioSampleRate, loudest
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// The fixtures play a 440 Hz tone for 12 s in AAC, Vorbis and Opus.
func TestSoundtracksPlayForTheirLength(t *testing.T) {
	for _, name := range []string{"h264.mp4", "vp8.webm", "vp9.webm"} {
		stream, err := openVideoFixture(t, name).Soundtrack()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if seconds, loudest := playedSeconds(t, stream); seconds < 11.8 || seconds > 12.2 || loudest < 0.05 {
			t.Errorf("%s: %.2f s, loudest %.3f, want 12 s of a tone", name, seconds, loudest)
		}
	}
}

func TestAVideoWithoutSound(t *testing.T) {
	video := openVideoFixture(t, "h264.mp4")
	video.container.sound = nil
	if _, err := video.Soundtrack(); !errors.Is(err, ErrNoSound) {
		t.Errorf("error = %v", err)
	}
}

// loudStream plays left samples as loud as they can be; testfakes imports this
// package, so its stream cannot be used here.
type loudStream struct{ left int }

func (s *loudStream) Read(samples []float32) (int, error) {
	if s.left == 0 {
		return 0, io.EOF
	}
	s.left--
	samples[0] = 1
	return 1, nil
}

func (s *loudStream) Close() error { return nil }

func TestSoundThatStartsLateKeepsItsInstants(t *testing.T) {
	inner := &loudStream{left: 2}
	stream := &delayedStream{Stream: inner, silence: silentSamples(time.Second)}
	if seconds, loudest := playedSeconds(t, stream); seconds <= 1 || seconds > 1.001 || loudest != 1 {
		t.Errorf("%.4f s, loudest %.1f", seconds, loudest)
	}
	if silentSamples(-time.Second) != 0 {
		t.Error("a negative start made silence")
	}
}
