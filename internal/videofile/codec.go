package videofile

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"time"
)

const (
	// maxPicturePixels is refused from the header, before any is allocated:
	// 8K is 33 million.
	maxPicturePixels = 36_000_000
	// maxSampleBytes bounds one compressed picture, which is read whole.
	maxSampleBytes = 64 << 20
	// decoderThreads: a panic in a goroutine of a decoder could not be
	// recovered, and would end cade.
	decoderThreads = 1
)

// ErrUnsupportedCodec is a video whose pictures no decoder here reads.
var ErrUnsupportedCodec = errors.New("unsupported video codec")

// picture is one decoded picture, still in the decoder's memory.
type picture interface {
	toRGBA() *image.RGBA
	// release gives the memory back; the picture is not used after it.
	release()
}

// pictures decodes a run of samples, in the order they are shown. next returns
// io.EOF after the last.
type pictures interface {
	next() (picture, time.Duration, error)
}

// codec opens the pictures of a track named by one of names, the MP4 and the
// Matroska ones.
type codec struct {
	names []string
	open  func(run samples) (pictures, error)
}

var codecs = []codec{
	{names: []string{"avc1", "avc3", "V_MPEG4/ISO/AVC"}, open: openH264},
	{names: []string{"hvc1", "hev1", "V_MPEGH/ISO/HEVC"}, open: openH265},
	{names: []string{"av01", "V_AV1"}, open: openAV1},
	{names: []string{"vp08", "V_VP8"}, open: openVP8},
	{names: []string{"vp09", "V_VP9"}, open: openVP9},
}

func codecNamed(name string) (codec, error) {
	for _, known := range codecs {
		if slices.Contains(known.names, name) {
			return known, nil
		}
	}
	return codec{}, fmt.Errorf("codec %q: %w", name, ErrUnsupportedCodec)
}

// run is count samples of a track from first on: a key picture alone, or all
// that depend on it.
type run struct {
	samples
	first, count int
}

func (r run) Len() int { return r.count }

func (r run) SampleTime(i int) (time.Duration, bool) { return r.samples.SampleTime(r.first + i) }

func (r run) sampleBytes(i int) int { return r.samples.sampleBytes(r.first + i) }

func (r run) SampleData(i int, buffer []byte) (content, config []byte, err error) {
	if size := r.sampleBytes(i); size > maxSampleBytes {
		return nil, nil, fmt.Errorf("compressed picture of %d bytes, limit %d", size, maxSampleBytes)
	}
	return r.samples.SampleData(r.first+i, buffer)
}

// chromaLayout names how much smaller the chroma planes are than the luma, as
// the bitstreams of H.265 number it.
type chromaLayout int

const (
	chromaNone chromaLayout = iota
	chroma420
	chroma422
	chroma444
)

func (l chromaLayout) halves() (halfX, halfY bool) {
	return l == chroma420 || l == chroma422, l == chroma420
}

// planesPicture is a picture with its planes; giveBack returns its memory.
type planesPicture struct {
	planes
	giveBack func()
}

func (p planesPicture) release() { p.giveBack() }
