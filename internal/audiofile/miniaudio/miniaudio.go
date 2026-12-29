// Package miniaudio decodes wav, flac and mp3 and changes sample rates,
// through the miniaudio.h that llama.cpp vendors (#59). Package audiofile is
// its only caller.
package miniaudio

/*
#cgo CFLAGS: -O2 -I${SRCDIR}/../../../third_party/llama.cpp/vendor/miniaudio
#cgo !windows LDFLAGS: -lm
#include <stdlib.h>
#include "cade_audio.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"unsafe"
)

// Format is a file format miniaudio decodes.
type Format int

const (
	WAV  Format = C.CADE_AUDIO_WAV
	FLAC Format = C.CADE_AUDIO_FLAC
	MP3  Format = C.CADE_AUDIO_MP3
)

// Decoder reads one file as mono samples from -1 to 1.
type Decoder struct {
	decoder *C.cade_audio_decoder
	// encoded is C's own copy of the file: the decoder keeps a pointer to it.
	encoded unsafe.Pointer
}

// OpenDecoder opens raw, a whole file, to be read at rate Hz. Call Close to
// release it.
//
//	decoder, err := miniaudio.OpenDecoder(raw, miniaudio.MP3, 16000)
func OpenDecoder(raw []byte, format Format, rate int) (*Decoder, error) {
	if len(raw) == 0 {
		return nil, errors.New("audio file of 0 bytes, expected a header")
	}
	encoded := C.CBytes(raw)
	decoder := C.cade_audio_decoder_open(encoded, C.size_t(len(raw)), uint32(format), C.uint32_t(rate))
	if decoder == nil {
		C.free(encoded)
		return nil, fmt.Errorf("audio file of %d bytes is not readable as format %d", len(raw), format)
	}
	return &Decoder{decoder: decoder, encoded: encoded}, nil
}

// Read fills samples, returning io.EOF at the end.
func (d *Decoder) Read(samples []float32) (int, error) {
	if len(samples) == 0 {
		return 0, nil
	}
	count := int(C.cade_audio_decoder_read(d.decoder, (*C.float)(unsafe.Pointer(&samples[0])), C.uint64_t(len(samples))))
	if count < 0 {
		return 0, errors.New("decode audio: miniaudio reported an error")
	}
	if count == 0 {
		return 0, io.EOF
	}
	return count, nil
}

// Close releases the decoder and its copy of the file.
func (d *Decoder) Close() error {
	C.cade_audio_decoder_close(d.decoder)
	C.free(d.encoded)
	return nil
}

// Converter turns interleaved frames into mono samples at another rate.
type Converter struct {
	converter *C.cade_audio_converter
	channels  int
}

// OpenConverter converts frames of channels samples at rateIn to mono at
// rateOut. Call Close to release it.
//
//	converter, err := miniaudio.OpenConverter(2, 44100, 16000)
func OpenConverter(channels, rateIn, rateOut int) (*Converter, error) {
	if channels <= 0 || rateIn <= 0 || rateOut <= 0 {
		return nil, fmt.Errorf("convert %d channels from %d Hz to %d Hz: expected positive values", channels, rateIn, rateOut)
	}
	converter := C.cade_audio_converter_open(C.uint32_t(channels), C.uint32_t(rateIn), C.uint32_t(rateOut))
	if converter == nil {
		return nil, fmt.Errorf("convert %d channels from %d Hz to %d Hz: not supported by miniaudio", channels, rateIn, rateOut)
	}
	return &Converter{converter: converter, channels: channels}, nil
}

// Convert reads frames into samples: consumed is how many values of frames it
// used, produced how many samples it wrote.
func (c *Converter) Convert(frames, samples []float32) (consumed, produced int, err error) {
	if len(frames) < c.channels || len(samples) == 0 {
		return 0, 0, nil
	}
	var framesUsed, samplesMade C.uint64_t
	status := C.cade_audio_converter_process(c.converter, (*C.float)(unsafe.Pointer(&frames[0])), C.uint64_t(len(frames)/c.channels), &framesUsed,
		(*C.float)(unsafe.Pointer(&samples[0])), C.uint64_t(len(samples)), &samplesMade)
	if status != 0 {
		return 0, 0, fmt.Errorf("convert %d values of %d channels: miniaudio status %d", len(frames), c.channels, int(status))
	}
	return int(framesUsed) * c.channels, int(samplesMade), nil
}

// Close releases the converter.
func (c *Converter) Close() error {
	C.cade_audio_converter_close(c.converter)
	return nil
}
