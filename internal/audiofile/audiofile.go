// Package audiofile turns the audio files of a folder into the samples a
// speech model reads (#59), without ffmpeg.
package audiofile

import (
	"bytes"
	"errors"
	"fmt"
	pathpkg "path"
	"slices"
	"strings"

	"github.com/chipskein/cade/internal/audiofile/miniaudio"
	"github.com/chipskein/cade/internal/llm"
)

// Stream reads one audio as mono samples, from -1 to 1, at
// llm.AudioSampleRate. Read returns io.EOF at the end. How long the audio is
// is known only by reading it: a header can say anything.
type Stream interface {
	Read(samples []float32) (int, error)
	Close() error
}

// Reader opens an audio file from its bytes.
type Reader interface {
	Open(raw []byte) (Stream, error)
}

// ErrUnknownFormat is a file that has an audio extension and is not one of
// the formats read.
var ErrUnknownFormat = errors.New("not a known audio format")

var extensions = []string{".wav", ".mp3", ".flac", ".ogg", ".oga", ".opus", ".m4a"}

// IsAudio reports whether path has the extension of a format DecoderReader
// reads.
//
//	audiofile.IsAudio("/reunioes/Deploy.MP3") // true
func IsAudio(path string) bool {
	return slices.Contains(extensions, strings.ToLower(pathpkg.Ext(path)))
}

// container is one format, known by its first bytes: an extension is often
// wrong, and a decoder must not be handed another format's bytes.
type container struct {
	matches func(raw []byte) bool
	open    func(raw []byte) (Stream, error)
}

var containers = []container{
	{matches: isWAV, open: miniaudioOpener(miniaudio.WAV)},
	{matches: isFLAC, open: miniaudioOpener(miniaudio.FLAC)},
	{matches: isMP3, open: miniaudioOpener(miniaudio.MP3)},
	{matches: isOpus, open: guardedOpener(openOpus)},
	{matches: isVorbis, open: guardedOpener(openVorbis)},
	{matches: isMP4, open: guardedOpener(openMP4)},
}

// DecoderReader is the Reader of the program.
type DecoderReader struct{}

var _ Reader = DecoderReader{}

// Open finds the format of raw by its first bytes. Call Close on the stream.
//
//	stream, err := audiofile.DecoderReader{}.Open(raw)
func (DecoderReader) Open(raw []byte) (Stream, error) {
	for _, format := range containers {
		if format.matches(raw) {
			return format.open(raw)
		}
	}
	return nil, fmt.Errorf("audio of %d bytes starting with %x: %w, expected one of %v", len(raw), raw[:min(len(raw), signatureShown)], ErrUnknownFormat, extensions)
}

// signatureShown is how many first bytes an error shows.
const signatureShown = 8

func miniaudioOpener(format miniaudio.Format) func([]byte) (Stream, error) {
	return func(raw []byte) (Stream, error) {
		decoder, err := miniaudio.OpenDecoder(raw, format, llm.AudioSampleRate)
		if err != nil {
			return nil, err
		}
		return decoder, nil
	}
}

// The RIFF header holds the size of the file between its two names.
const (
	riffName    = "RIFF"
	waveName    = "WAVE"
	waveNameAt  = 8
	flacName    = "fLaC"
	id3Name     = "ID3"
	mp3SyncByte = 0xFF
	// mp3SyncMask covers the rest of the sync word, and mp3LayerMask the
	// layer, 00 in an AAC (ADTS) file, which starts with the same bits.
	mp3SyncMask  = 0xE0
	mp3LayerMask = 0x06
)

func isWAV(raw []byte) bool {
	return bytes.HasPrefix(raw, []byte(riffName)) && len(raw) > waveNameAt && bytes.HasPrefix(raw[waveNameAt:], []byte(waveName))
}

func isFLAC(raw []byte) bool {
	return bytes.HasPrefix(raw, []byte(flacName))
}

func isMP3(raw []byte) bool {
	if bytes.HasPrefix(raw, []byte(id3Name)) {
		return true
	}
	return len(raw) > 1 && raw[0] == mp3SyncByte && raw[1]&mp3SyncMask == mp3SyncMask && raw[1]&mp3LayerMask != 0
}
