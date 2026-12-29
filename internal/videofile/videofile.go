// Package videofile reads the video files of a folder (#60): pictures along
// their length and the sound, in pure Go, without ffmpeg.
package videofile

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	pathpkg "path"
	"slices"
	"strings"
	"time"

	"github.com/gen2brain/demux/mkv"
	"github.com/gen2brain/demux/mp4"
)

// Frame is one picture of a video and when it is shown.
type Frame struct {
	At    time.Duration
	Image *image.RGBA
}

// ErrUnknownFormat is a file that has a video extension and is not one of the
// containers read.
var ErrUnknownFormat = errors.New("not a known video format")

// ErrNoTracks is a container with neither pictures nor sound.
var ErrNoTracks = errors.New("no video or audio track")

var extensions = []string{".mp4", ".m4v", ".mov", ".mkv", ".webm"}

// IsVideo reports whether path has the extension of a container read here.
//
//	videofile.IsVideo("/reunioes/Deploy.MP4") // true
func IsVideo(path string) bool {
	return slices.Contains(extensions, strings.ToLower(pathpkg.Ext(path)))
}

// samples is a track: compressed pictures or sound, in decoding order.
type samples interface {
	Len() int
	// SampleTime is when sample i is shown, and whether it needs no other to
	// be decoded.
	SampleTime(i int) (at time.Duration, key bool)
	SampleData(i int, buffer []byte) (content, config []byte, err error)
	sampleBytes(i int) int
}

// track is one track with what tells its decoder.
type track struct {
	samples
	codec string
}

// container is an open file: a nil track is one it does not have.
type container struct {
	pictures *track
	sound    *track
	// turns shows the pictures upright.
	turns quarterTurns
}

type mp4Samples struct{ *mp4.Track }

func (s mp4Samples) sampleBytes(i int) int { return s.Info(i).Size }

type mkvSamples struct{ *mkv.Track }

func (s mkvSamples) sampleBytes(i int) int { return s.Info(i).Size }

// signatureBytes covers the first box's name, or the EBML mark.
const (
	signatureBytes = 8
	boxNameAt      = 4
)

var (
	ebmlMark = []byte{0x1A, 0x45, 0xDF, 0xA3}
	// firstBoxes open an MP4 or a QuickTime file; old ones have no ftyp.
	firstBoxes = []string{"ftyp", "moov", "mdat", "wide", "free", "skip"}
)

// openContainer finds the format of file by its first bytes: an extension is
// often wrong.
func openContainer(file io.ReaderAt, size int64) (container, error) {
	signature := make([]byte, signatureBytes)
	if _, err := file.ReadAt(signature, 0); err != nil {
		return container{}, fmt.Errorf("read the first %d bytes of a video of %d: %w", signatureBytes, size, err)
	}
	if bytes.HasPrefix(signature, ebmlMark) {
		return openMatroska(file, size)
	}
	if slices.Contains(firstBoxes, string(signature[boxNameAt:])) {
		return openMP4(file, size)
	}
	return container{}, fmt.Errorf("video of %d bytes starting with %x: %w, expected one of %v", size, signature, ErrUnknownFormat, extensions)
}

func openMP4(file io.ReaderAt, size int64) (container, error) {
	opened, err := mp4.Open(file, size)
	if err != nil {
		return container{}, fmt.Errorf("open an MP4 of %d bytes: %w", size, err)
	}
	var found container
	if pictures := opened.Video(); pictures != nil {
		found.pictures = &track{samples: mp4Samples{pictures}, codec: pictures.Codec}
		found.turns = mp4Turns(file, size, pictures.ID)
	}
	if sound := opened.Audio(); sound != nil {
		found.sound = &track{samples: mp4Samples{sound}, codec: sound.Codec}
	}
	return found.checked()
}

func openMatroska(file io.ReaderAt, size int64) (container, error) {
	opened, err := mkv.Open(file, size)
	if err != nil {
		return container{}, fmt.Errorf("open a Matroska file of %d bytes: %w", size, err)
	}
	var found container
	if pictures := opened.Video(); pictures != nil {
		found.pictures = &track{samples: mkvSamples{pictures}, codec: pictures.Codec}
	}
	if sound := opened.Audio(); sound != nil {
		found.sound = &track{samples: mkvSamples{sound}, codec: sound.Codec}
	}
	return found.checked()
}

func (c container) checked() (container, error) {
	if c.pictures == nil && c.sound == nil {
		return container{}, ErrNoTracks
	}
	return c, nil
}

// duration is when the last picture or sound starts, read from the samples: a
// header can say anything.
func (c container) duration() time.Duration {
	var last time.Duration
	for _, one := range []*track{c.pictures, c.sound} {
		if one == nil {
			continue
		}
		for i := range one.Len() {
			at, _ := one.SampleTime(i)
			last = max(last, at)
		}
	}
	return last
}
