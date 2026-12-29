package testfakes

import (
	"io"

	"github.com/chipskein/cade/internal/audiofile"
)

// FakeAudioStream plays Samples, then fails with FailWith or ends.
type FakeAudioStream struct {
	Samples  []float32
	FailWith error
	Closed   bool
}

var _ audiofile.Stream = (*FakeAudioStream)(nil)

func (f *FakeAudioStream) Read(samples []float32) (int, error) {
	count := copy(samples, f.Samples)
	f.Samples = f.Samples[count:]
	if count > 0 {
		return count, nil
	}
	if f.FailWith != nil {
		return 0, f.FailWith
	}
	return 0, io.EOF
}

func (f *FakeAudioStream) Close() error {
	f.Closed = true
	return nil
}

// FakeAudioReader opens the stream of Streams whose key is the file's
// content; any other file is not audio.
type FakeAudioReader struct {
	Streams map[string]func() audiofile.Stream
	Opened  int
}

var _ audiofile.Reader = (*FakeAudioReader)(nil)

func (f *FakeAudioReader) Open(raw []byte) (audiofile.Stream, error) {
	f.Opened++
	open, known := f.Streams[string(raw)]
	if !known {
		return nil, audiofile.ErrUnknownFormat
	}
	return open(), nil
}
