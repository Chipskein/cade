package videofile

import (
	"errors"
	"io"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/llm"
)

// ErrNoSound is a video without a sound track.
var ErrNoSound = errors.New("the video has no sound")

func (v *openVideo) Soundtrack() (audiofile.Stream, error) {
	sound := v.container.sound
	if sound == nil || sound.Len() == 0 {
		return nil, ErrNoSound
	}
	units := run{samples: sound.samples, count: sound.Len()}
	_, settings, err := units.SampleData(0, nil)
	if err != nil {
		return nil, err
	}
	stream, err := audiofile.OpenTrack(sound.codec, settings, packetsOf(units))
	if err != nil {
		return nil, err
	}
	starts, _ := units.SampleTime(0)
	return &delayedStream{Stream: stream, silence: silentSamples(starts)}, nil
}

// packetsOf reads the units of a track one at a time.
func packetsOf(units run) audiofile.PacketSource {
	var buffer []byte
	index := 0
	return func() ([]byte, error) {
		if index == units.Len() {
			return nil, io.EOF
		}
		content, _, err := units.SampleData(index, buffer)
		if err != nil {
			return nil, err
		}
		buffer = content
		index++
		return content, nil
	}
}

func silentSamples(length time.Duration) int {
	return int(max(length, 0) * llm.AudioSampleRate / time.Second)
}

// delayedStream starts with silence when the sound starts after the pictures,
// so an instant in it is an instant of the video.
type delayedStream struct {
	audiofile.Stream
	silence int
}

func (s *delayedStream) Read(samples []float32) (int, error) {
	if s.silence == 0 {
		return s.Stream.Read(samples)
	}
	count := min(s.silence, len(samples))
	clear(samples[:count])
	s.silence -= count
	return count, nil
}
