package transcription

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

func noise(length time.Duration, amplitude float64) []float32 {
	source := rand.New(rand.NewPCG(1, 2))
	samples := make([]float32, samplesIn(length))
	for index := range samples {
		samples[index] = float32(source.NormFloat64() * amplitude)
	}
	return samples
}

func scaled(samples []float32, factor float32) []float32 {
	for index := range samples {
		samples[index] *= factor
	}
	return samples
}

// Regression: a fixed volume threshold dropped 4 of 5 English FLEURS clips,
// recorded below -60 dBFS.
func TestMayHoldSpeech(t *testing.T) {
	const faint = 1e-4
	cases := map[string]struct {
		samples []float32
		want    bool
	}{
		"speech":                   {speech(5 * time.Second), true},
		"faint speech":             {scaled(speech(5*time.Second), faint), true},
		"one word in long silence": {slices.Concat(silence(20*time.Second), speech(500*time.Millisecond), silence(9*time.Second)), true},
		"one word in faint noise":  {slices.Concat(noise(20*time.Second, faint), speech(500*time.Millisecond), noise(9*time.Second, faint)), true},
		"a word on its own":        {speech(400 * time.Millisecond), true},
		"silence":                  {silence(5 * time.Second), false},
		"faint noise":              {noise(3*time.Second, faint), false},
		"loud noise":               {noise(30*time.Second, 0.1), false},
		"a click in faint noise":   {slices.Concat(noise(20*time.Second, faint), speech(50*time.Millisecond), noise(9*time.Second, faint)), false},
		"nothing":                  {nil, false},
	}
	for name, test := range cases {
		if got := mayHoldSpeech(test.samples); got != test.want {
			t.Errorf("%s: mayHoldSpeech = %v, want %v", name, got, test.want)
		}
	}
}
