package audiofile

import (
	"errors"
	"io"
	"testing"

	"github.com/chipskein/cade/internal/syntheticaudio"
)

// stereoSource gives values, two channels at 32 kHz, a few at a time.
type stereoSource struct{ values []float32 }

func (s *stereoSource) Read(frames []float32) (int, error) {
	count := copy(frames[:min(len(frames), 100)], s.values)
	s.values = s.values[count:]
	if count == 0 {
		return 0, io.EOF
	}
	return count, nil
}

func (s *stereoSource) Channels() int { return 2 }

func (s *stereoSource) SampleRate() int { return 32000 }

func TestConvertedStreamMixesAndResamples(t *testing.T) {
	var values []float32
	for _, sample := range syntheticaudio.Tone(testToneHz, 32000, 32000) {
		values = append(values, sample, sample)
	}
	stream, err := newConvertedStream(&stereoSource{values: values})
	if err != nil {
		t.Fatal(err)
	}
	expectOneSecondTone(t, readStream(t, stream))
}

// panickingStream is a decoder with a bug.
type panickingStream struct{ Stream }

func (panickingStream) Read([]float32) (int, error) { panic("index out of range") }

func TestGuardedStreamTurnsAPanicIntoAnError(t *testing.T) {
	stream, err := guardedOpener(func([]byte) (Stream, error) { return panickingStream{}, nil })(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Read(nil); !errors.Is(err, ErrDecoderPanic) {
		t.Fatalf("expected %v, got %v", ErrDecoderPanic, err)
	}
	_, err = guardedOpener(func([]byte) (Stream, error) { panic("bad header") })(nil)
	if !errors.Is(err, ErrDecoderPanic) {
		t.Fatalf("expected %v on open, got %v", ErrDecoderPanic, err)
	}
}
