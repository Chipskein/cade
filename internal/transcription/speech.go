package transcription

import (
	"math"
	"slices"
	"time"
)

// Whether anyone may be speaking is told from how much the volume varies, not
// from how loud it is: a clear voice can be recorded below -80 dBFS, and the
// model makes up whole sentences for faint, steady noise. Measured on FLEURS:
// speech varies by 4.6 dB or more even under noise as loud as itself, and
// noise alone by up to 3.2 dB (docs/BENCHMARKS.md).
const (
	volumeWindow     = 100 * time.Millisecond
	minVariationDB   = 4
	quietShare       = 10
	decibelsPerTenth = 10
	// loudWindows leaves out a click, but not a single word in 30 s.
	loudWindows = 2
	// digitalSilence is far below what 16 bits can record.
	digitalSilence = 1e-12
)

// mayHoldSpeech is false for silence and for steady noise.
func mayHoldSpeech(samples []float32) bool {
	window := samplesIn(volumeWindow)
	powers := make([]float64, 0, len(samples)/window+1)
	for chunk := range slices.Chunk(samples, window) {
		powers = append(powers, power(chunk))
	}
	if len(powers) == 0 {
		return false
	}
	slices.Sort(powers)
	quiet := powers[len(powers)/quietShare]
	loud := powers[len(powers)-1-min(loudWindows, len(powers)/quietShare)]
	if loud < digitalSilence {
		return false
	}
	return decibelsPerTenth*math.Log10(loud/max(quiet, digitalSilence)) >= minVariationDB
}
