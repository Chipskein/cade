package testfakes

import (
	"errors"
	"io"
	"testing"

	"github.com/chipskein/cade/internal/audiofile"
)

func TestFakeAudioStreamPlaysThenEndsOrFails(t *testing.T) {
	failure := errors.New("bad block")
	for _, want := range []error{io.EOF, failure} {
		stream := &FakeAudioStream{Samples: make([]float32, 3)}
		if want == failure {
			stream.FailWith = failure
		}
		block := make([]float32, 2)
		first, _ := stream.Read(block)
		second, _ := stream.Read(block)
		if _, err := stream.Read(block); first != 2 || second != 1 || !errors.Is(err, want) {
			t.Fatalf("expected 2 and 1 samples and %v, got %d, %d and %v", want, first, second, err)
		}
	}
}

func TestFakeAudioReaderKnowsOnlyItsFiles(t *testing.T) {
	reader := &FakeAudioReader{Streams: map[string]func() audiofile.Stream{"nota": func() audiofile.Stream { return &FakeAudioStream{} }}}
	if _, err := reader.Open([]byte("nota")); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Open([]byte("outra")); !errors.Is(err, audiofile.ErrUnknownFormat) || reader.Opened != 2 {
		t.Fatalf("expected %v on the second of 2 files, got %v after %d", audiofile.ErrUnknownFormat, err, reader.Opened)
	}
}
