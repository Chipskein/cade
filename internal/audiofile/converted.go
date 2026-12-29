package audiofile

import (
	"errors"
	"fmt"
	"io"

	"github.com/chipskein/cade/internal/audiofile/miniaudio"
	"github.com/chipskein/cade/internal/llm"
)

// frameSource is a decoder that gives interleaved samples at the file's own
// rate. Read returns io.EOF at the end, and never samples with it.
type frameSource interface {
	Read(frames []float32) (int, error)
	Channels() int
	SampleRate() int
}

// convertedValues is how many values are converted at a time.
const convertedValues = 8192

// convertedStream is a frameSource as mono samples at the model's rate.
type convertedStream struct {
	source    frameSource
	converter *miniaudio.Converter
	frames    []float32
	// pending is the part of frames decoded and not converted yet.
	pending []float32
}

var _ Stream = (*convertedStream)(nil)

func newConvertedStream(source frameSource) (Stream, error) {
	converter, err := miniaudio.OpenConverter(source.Channels(), source.SampleRate(), llm.AudioSampleRate)
	if err != nil {
		return nil, err
	}
	// A whole number of frames, or a stereo pair could be split.
	size := convertedValues - convertedValues%source.Channels()
	return &convertedStream{source: source, converter: converter, frames: make([]float32, max(size, source.Channels()))}, nil
}

func (s *convertedStream) Read(samples []float32) (int, error) {
	for {
		consumed, produced, err := s.converter.Convert(s.pending, samples)
		if err != nil {
			return 0, err
		}
		s.pending = s.pending[consumed:]
		if produced > 0 || len(samples) == 0 {
			return produced, nil
		}
		if err := s.decodeMore(); err != nil {
			return 0, err
		}
	}
}

func (s *convertedStream) decodeMore() error {
	count, err := s.source.Read(s.frames)
	if count > 0 {
		s.pending = s.frames[:count-count%s.source.Channels()]
		return nil
	}
	if err == nil {
		return io.ErrNoProgress
	}
	return err
}

func (s *convertedStream) Close() error {
	return s.converter.Close()
}

// ErrDecoderPanic is a file that made a decoder panic: a crafted or damaged
// one must cost itself, not the run.
var ErrDecoderPanic = errors.New("the decoder gave up on the file")

func recoverAs(err *error) {
	if cause := recover(); cause != nil {
		*err = fmt.Errorf("%w: %v", ErrDecoderPanic, cause)
	}
}

// guardedOpener and guardedStream contain the panics of the Go decoders.
func guardedOpener(open func([]byte) (Stream, error)) func([]byte) (Stream, error) {
	return func(raw []byte) (stream Stream, err error) {
		defer recoverAs(&err)
		opened, err := open(raw)
		if err != nil {
			return nil, err
		}
		return guardedStream{opened}, nil
	}
}

type guardedStream struct{ Stream }

func (g guardedStream) Read(samples []float32) (count int, err error) {
	defer recoverAs(&err)
	return g.Stream.Read(samples)
}
