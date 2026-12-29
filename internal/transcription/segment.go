// Package transcription writes down what is said in an audio, in parts that
// know when they start (#59).
package transcription

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/llm"
)

// A segment is cut at the quietest point of its last cutSearch, so a word is
// rarely split. Thirty seconds is what the audio encoder reads at once, and
// how far off a cited instant can be: the model gives no times of its own.
const (
	maxSegment = 30 * time.Second
	cutSearch  = 10 * time.Second
	// quietFrame is how long a pause must be to be told from the gaps inside
	// a word; quietStep is how finely it is looked for.
	quietFrame = 200 * time.Millisecond
	quietStep  = 20 * time.Millisecond
)

// readBlock is how many samples are asked of the decoder at a time.
const readBlock = llm.AudioSampleRate / 2

func samplesIn(length time.Duration) int {
	return int(length * llm.AudioSampleRate / time.Second)
}

func lengthOf(samples int) time.Duration {
	return time.Duration(samples) * time.Second / llm.AudioSampleRate
}

// segment is a stretch of an audio.
type segment struct {
	start   time.Duration
	samples []float32
}

// segmenter splits a stream, holding one segment in memory at a time.
type segmenter struct {
	stream   audiofile.Stream
	pending  []float32
	consumed int
	ended    bool
}

// next returns io.EOF after the last segment.
func (s *segmenter) next() (segment, error) {
	if err := s.fill(samplesIn(maxSegment)); err != nil {
		return segment{}, err
	}
	if len(s.pending) == 0 {
		return segment{}, io.EOF
	}
	cut := len(s.pending)
	if !s.ended {
		cut = quietestCut(s.pending)
	}
	part := segment{start: lengthOf(s.consumed), samples: append([]float32(nil), s.pending[:cut]...)}
	s.pending = append(s.pending[:0], s.pending[cut:]...)
	s.consumed += cut
	return part, nil
}

// fill reads until want samples are pending or the audio ends.
func (s *segmenter) fill(want int) error {
	for !s.ended && len(s.pending) < want {
		block := make([]float32, min(readBlock, want-len(s.pending)))
		count, err := s.stream.Read(block)
		s.pending = append(s.pending, block[:count]...)
		if errors.Is(err, io.EOF) {
			s.ended = true
			return nil
		}
		if err != nil {
			return fmt.Errorf("read audio after %v: %w", lengthOf(s.consumed+len(s.pending)), err)
		}
	}
	return nil
}

// quietestCut is the middle of the quietest frame in the last cutSearch of
// samples.
func quietestCut(samples []float32) int {
	frame, step := samplesIn(quietFrame), samplesIn(quietStep)
	best, bestPower := len(samples), power(samples[len(samples)-frame:])
	for start := len(samples) - frame; start >= len(samples)-samplesIn(cutSearch); start -= step {
		if quiet := power(samples[start : start+frame]); quiet < bestPower {
			best, bestPower = start+frame/2, quiet
		}
	}
	return best
}

// power is the mean square of samples.
func power(samples []float32) float64 {
	sum := 0.0
	for _, sample := range samples {
		sum += float64(sample) * float64(sample)
	}
	return sum / float64(max(len(samples), 1))
}
