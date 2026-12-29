package audiofile

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/syntheticaudio"
)

const (
	testToneHz = 440
	// compressedTones is how many files testdata/generate.sh writes.
	compressedTones = 3
)

func readAll(t *testing.T, raw []byte) []float32 {
	t.Helper()
	stream, err := DecoderReader{}.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	return readStream(t, stream)
}

func readStream(t *testing.T, stream Stream) []float32 {
	t.Helper()
	defer stream.Close()
	var samples []float32
	block := make([]float32, 1000)
	for {
		count, err := stream.Read(block)
		samples = append(samples, block[:count]...)
		if errors.Is(err, io.EOF) {
			return samples
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// frequencyOf counts the upward zero crossings, one per cycle.
func frequencyOf(samples []float32) float64 {
	crossings := 0
	for index := 1; index < len(samples); index++ {
		if samples[index-1] < 0 && samples[index] >= 0 {
			crossings++
		}
	}
	return float64(crossings) * llm.AudioSampleRate / float64(len(samples))
}

func expectOneSecondTone(t *testing.T, samples []float32) {
	t.Helper()
	if math.Abs(float64(len(samples)-llm.AudioSampleRate)) > llm.AudioSampleRate/20 {
		t.Fatalf("expected about %d samples, got %d", llm.AudioSampleRate, len(samples))
	}
	if got := frequencyOf(samples); math.Abs(got-testToneHz) > 10 {
		t.Fatalf("expected a tone of about %d Hz, got %.0f Hz", testToneHz, got)
	}
}

func TestOpenReadsAWAVAtTheModelRate(t *testing.T) {
	expectOneSecondTone(t, readAll(t, syntheticaudio.WAV(syntheticaudio.Tone(testToneHz, 44100, 44100), 1, 44100)))
}

// The tones are one second of 440 Hz, in stereo at 44.1 or 48 kHz, written by
// testdata/generate.sh.
func TestOpenReadsEachCompressedFormat(t *testing.T) {
	files, err := filepath.Glob("testdata/tone*.*")
	if err != nil || len(files) != compressedTones {
		t.Fatalf("expected %d tones, got %v (err %v)", compressedTones, files, err)
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			expectOneSecondTone(t, readAll(t, raw))
		})
	}
}

func TestOpenMixesStereoDown(t *testing.T) {
	mono := syntheticaudio.Tone(testToneHz, 48000, 48000)
	stereo := make([]float32, 0, 2*len(mono))
	for _, sample := range mono {
		stereo = append(stereo, sample, sample)
	}
	expectOneSecondTone(t, readAll(t, syntheticaudio.WAV(stereo, 2, 48000)))
}

// A header may promise hours the file does not hold: only what is there comes
// out, so a limit counted on samples cannot be fooled.
func TestOpenReadsOnlyWhatATruncatedWAVHolds(t *testing.T) {
	raw := syntheticaudio.WAV(syntheticaudio.Tone(testToneHz, 16000, 16000), 1, 16000)
	binary.LittleEndian.PutUint32(raw[40:], math.MaxInt32)
	if samples := readAll(t, raw[:len(raw)/2]); len(samples) > llm.AudioSampleRate/2 {
		t.Fatalf("expected at most half a second, got %d samples", len(samples))
	}
}

func TestOpenRefusesWhatIsNotAudio(t *testing.T) {
	for name, raw := range map[string][]byte{"empty": nil, "text": []byte("uma nota qualquer"), "ADTS": {0xFF, 0xF1, 0x50, 0x80}} {
		if _, err := (DecoderReader{}).Open(raw); !errors.Is(err, ErrUnknownFormat) {
			t.Errorf("%s: expected %v, got %v", name, ErrUnknownFormat, err)
		}
	}
}

func TestOpenRefusesACorruptFile(t *testing.T) {
	for name, raw := range map[string][]byte{"wav": []byte("RIFF\x10\x00\x00\x00WAVEjunkjunk"), "flac": []byte("fLaC and nothing else"), "mp3": []byte("ID3 and nothing else")} {
		if stream, err := (DecoderReader{}).Open(raw); err == nil {
			stream.Close()
			t.Errorf("%s: expected a header with nothing after it to be refused", name)
		}
	}
}

func TestIsAudio(t *testing.T) {
	for path, want := range map[string]bool{"/a/Reuniao.MP3": true, "nota.wav": true, "x.flac": true, "x.txt": false, "mp3": false} {
		if got := IsAudio(path); got != want {
			t.Errorf("IsAudio(%q) = %v, expected %v", path, got, want)
		}
	}
}
