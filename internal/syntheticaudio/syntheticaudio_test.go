package syntheticaudio

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

func TestToneStaysWithinItsAmplitude(t *testing.T) {
	loudest := float32(0)
	for _, sample := range Tone(440, 16000, 16000) {
		loudest = max(loudest, sample)
	}
	if loudest < 0.49 || loudest > 0.51 {
		t.Fatalf("expected a peak of about %v, got %v", toneAmplitude, loudest)
	}
}

func TestWAVDeclaresItsOwnSize(t *testing.T) {
	raw := WAV(make([]float32, 10), 2, 8000)
	if !bytes.HasPrefix(raw, []byte("RIFF")) || len(raw) != 44+20 {
		t.Fatalf("expected a 64-byte RIFF file, got %d bytes starting with %q", len(raw), raw[:4])
	}
	if declared := binary.LittleEndian.Uint32(raw[4:]); int(declared) != len(raw)-8 {
		t.Fatalf("expected a declared size of %d, got %d", len(raw)-8, declared)
	}
}

func TestSpeechRisesAndFalls(t *testing.T) {
	const rate = 1000
	samples := Speech(rate, rate)
	loud, quiet := slices.Max(samples[:200]), slices.Max(samples[200:400])
	if len(samples) != rate || quiet <= 0 || quiet > loud/2 {
		t.Fatalf("expected a loud syllable then a quiet one, got %v and %v", loud, quiet)
	}
}
