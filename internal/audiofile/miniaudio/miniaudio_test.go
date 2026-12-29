package miniaudio

import (
	"testing"

	"github.com/chipskein/cade/internal/syntheticaudio"
)

// Not checked with MP3: its frames have no signature, so its decoder finds one
// by chance in other data. Package audiofile looks at the file's first bytes.
func TestOpenDecoderRefusesAnotherFormat(t *testing.T) {
	raw := syntheticaudio.WAV(syntheticaudio.Tone(440, 16000, 1600), 1, 16000)
	if decoder, err := OpenDecoder(raw, FLAC, 16000); err == nil {
		decoder.Close()
		t.Error("expected a wav to be refused as flac")
	}
	if _, err := OpenDecoder(nil, WAV, 16000); err == nil {
		t.Error("expected 0 bytes to be refused")
	}
}

func TestConverterHalvesTheRateOfStereo(t *testing.T) {
	converter, err := OpenConverter(2, 32000, 16000)
	if err != nil {
		t.Fatal(err)
	}
	defer converter.Close()
	consumed, produced, err := converter.Convert(make([]float32, 2*3200), make([]float32, 3200))
	if err != nil || consumed != 2*3200 || produced < 1500 || produced > 1600 {
		t.Fatalf("expected 6400 values in and about 1600 samples out, got %d and %d (err %v)", consumed, produced, err)
	}
}

func TestOpenConverterRefusesNoChannels(t *testing.T) {
	if _, err := OpenConverter(0, 44100, 16000); err == nil {
		t.Fatal("expected 0 channels to be refused")
	}
}
