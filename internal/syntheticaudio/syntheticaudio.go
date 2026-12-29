// Package syntheticaudio makes the tones and wav files the tests of audio
// need (#59), so they carry no recorded voice.
package syntheticaudio

import (
	"bytes"
	"encoding/binary"
	"math"
)

const (
	toneAmplitude  = 0.5
	bytesPerSample = 2
	// A syllable in two is at a quarter of the volume, 12 dB below.
	voiceHertz         = 300
	syllablesPerSecond = 5
	unstressedVolume   = 0.25
	pcmHeaderBytes     = 16
	// riffHeaderBytes is everything of the RIFF size but the samples.
	riffHeaderBytes = 36
	pcmFormat       = 1
)

// Tone is count samples of a sine of hertz at rate.
//
//	second := syntheticaudio.Tone(440, 16000, 16000)
func Tone(hertz float64, rate, count int) []float32 {
	samples := make([]float32, count)
	for index := range samples {
		samples[index] = float32(toneAmplitude * math.Sin(2*math.Pi*hertz*float64(index)/float64(rate)))
	}
	return samples
}

// Speech is count samples at rate whose volume rises and falls as syllables
// do: a steady Tone is taken for noise.
//
//	second := syntheticaudio.Speech(16000, 16000)
func Speech(rate, count int) []float32 {
	samples := Tone(voiceHertz, rate, count)
	syllable := rate / syllablesPerSecond
	for index := range samples {
		if index/syllable%2 == 1 {
			samples[index] *= unstressedVolume
		}
	}
	return samples
}

// WAV is a 16-bit PCM file of interleaved samples from -1 to 1.
//
//	raw := syntheticaudio.WAV(samples, 1, 16000)
func WAV(samples []float32, channels, rate int) []byte {
	size := len(samples) * bytesPerSample
	var file bytes.Buffer
	file.WriteString("RIFF")
	appendValues(&file, uint32(riffHeaderBytes+size))
	file.WriteString("WAVEfmt ")
	appendValues(&file, uint32(pcmHeaderBytes), uint16(pcmFormat), uint16(channels), uint32(rate),
		uint32(rate*channels*bytesPerSample), uint16(channels*bytesPerSample), uint16(bytesPerSample*8))
	file.WriteString("data")
	appendValues(&file, uint32(size))
	for _, sample := range samples {
		appendValues(&file, int16(sample*math.MaxInt16))
	}
	return file.Bytes()
}

// appendValues writes fixed-size values, which binary.Write cannot fail on
// into a buffer.
func appendValues(file *bytes.Buffer, values ...any) {
	for _, value := range values {
		_ = binary.Write(file, binary.LittleEndian, value)
	}
}
