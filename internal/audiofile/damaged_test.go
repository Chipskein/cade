package audiofile

import (
	"errors"
	"io"
	"os"
	"testing"

	"github.com/chipskein/cade/internal/llm"
)

func readTone(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// drain reads stream to its end or first error, and how much it gave.
func drain(stream Stream) (int, error) {
	defer stream.Close()
	total := 0
	block := make([]float32, 1000)
	for {
		count, err := stream.Read(block)
		total += count
		if errors.Is(err, io.EOF) {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
}

// A damaged file gives an error or less audio: never a panic, nor more audio
// than it could hold.
func TestADamagedFileNeverPanics(t *testing.T) {
	for _, name := range []string{"tone.opus", "tone-voice.opus", "tone.ogg", "tone.mp3", "tone.flac", "tone.m4a"} {
		whole := readTone(t, name)
		for position := 0; position < len(whole); position += len(whole)/40 + 1 {
			damaged := append([]byte(nil), whole...)
			damaged[position] ^= 0xFF
			for _, raw := range [][]byte{damaged, whole[:position]} {
				stream, err := DecoderReader{}.Open(raw)
				if err != nil {
					continue
				}
				if total, _ := drain(stream); total > 2*llm.AudioSampleRate {
					t.Errorf("%s damaged at byte %d: %d samples of a one-second file", name, position, total)
				}
			}
		}
	}
}
