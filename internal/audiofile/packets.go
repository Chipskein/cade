package audiofile

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/jfreymuth/oggvorbis/vorbis"
)

// PacketSource gives the compressed units of a track in order, and io.EOF
// after the last. A unit is valid until the next call.
type PacketSource func() ([]byte, error)

// ErrUnsupportedCodec is a track no decoder here reads.
var ErrUnsupportedCodec = errors.New("unsupported audio codec")

// trackCodecs open the sound of a video by the name its container gives the
// codec, from the settings kept there (#60).
var trackCodecs = map[string]func(settings []byte, next PacketSource) (Stream, error){
	"mp4a":     openMP4Track,
	"A_AAC":    openAAC,
	"Opus":     openMP4OpusTrack,
	"A_OPUS":   openMatroskaOpusTrack,
	"A_VORBIS": openVorbisTrack,
}

// OpenTrack decodes the sound of a video, whose container is read elsewhere.
// codec is the name in the container ("mp4a", "A_OPUS") and settings what it
// keeps for the decoder.
//
//	stream, err := audiofile.OpenTrack("A_OPUS", track.CodecPrivate, next)
func OpenTrack(codec string, settings []byte, next PacketSource) (stream Stream, err error) {
	open, known := trackCodecs[codec]
	if !known {
		return nil, fmt.Errorf("sound in %q: %w", codec, ErrUnsupportedCodec)
	}
	defer recoverAs(&err)
	opened, err := open(settings, next)
	if err != nil {
		return nil, err
	}
	return guardedStream{opened}, nil
}

func openMP4Track(esds []byte, next PacketSource) (Stream, error) {
	config, found := aacConfigIn(esds)
	if !found {
		return nil, fmt.Errorf("AAC settings %x: %w", esds, errNoAACTrack)
	}
	return openAAC(config, next)
}

const (
	// The Opus settings of an MP4 are those of an Opus file without its name,
	// the first ones being the version, the channels and what to skip.
	mp4OpusBytes  = 4
	mp4ChannelsAt = 1
	mp4SkipAt     = 2
	// In Matroska they are the first packet of an Opus file.
	opusHeadBytes  = 12
	headChannelsAt = 9
	headSkipAt     = 10
)

func openMP4OpusTrack(settings []byte, next PacketSource) (Stream, error) {
	if len(settings) < mp4OpusBytes {
		return nil, fmt.Errorf("opus settings %x, expected at least %d bytes", settings, mp4OpusBytes)
	}
	return newOpusStream(next, int(settings[mp4ChannelsAt]), int(binary.BigEndian.Uint16(settings[mp4SkipAt:])))
}

func openMatroskaOpusTrack(settings []byte, next PacketSource) (Stream, error) {
	if len(settings) < opusHeadBytes {
		return nil, fmt.Errorf("opus settings %x, expected at least %d bytes", settings, opusHeadBytes)
	}
	return newOpusStream(next, int(settings[headChannelsAt]), int(binary.LittleEndian.Uint16(settings[headSkipAt:])))
}

// openVorbisTrack reads the three headers of a Vorbis stream, which Matroska
// keeps together: how many follow the first, the sizes of all but the last,
// and then the headers.
func openVorbisTrack(settings []byte, next PacketSource) (Stream, error) {
	headers, err := lacedPackets(settings)
	if err != nil {
		return nil, err
	}
	source := &vorbisSource{next: next}
	for _, header := range headers {
		if err := source.decoder.ReadHeader(header); err != nil {
			return nil, fmt.Errorf("read a vorbis header of %d bytes: %w", len(header), err)
		}
	}
	return newConvertedStream(source)
}

// lacedPackets splits packets stored together, each size a run of bytes that
// are added up and end at the first under 255.
func lacedPackets(raw []byte) ([][]byte, error) {
	const more = 255
	if len(raw) == 0 {
		return nil, errors.New("no vorbis headers, expected three")
	}
	at, sizes := 1, make([]int, raw[0])
	for index := range sizes {
		for ongoing := true; ongoing; at++ {
			if at >= len(raw) {
				return nil, fmt.Errorf("vorbis headers of %d bytes end inside their sizes", len(raw))
			}
			sizes[index] += int(raw[at])
			ongoing = raw[at] == more
		}
	}
	packets := make([][]byte, 0, len(sizes)+1)
	for _, size := range sizes {
		if size > len(raw)-at {
			return nil, fmt.Errorf("vorbis header of %d bytes, %d left", size, len(raw)-at)
		}
		packets = append(packets, raw[at:at+size])
		at += size
	}
	return append(packets, raw[at:]), nil
}

// vorbisSource decodes the packets of a track.
type vorbisSource struct {
	decoder vorbis.Decoder
	next    PacketSource
	pending []float32
}

func (s *vorbisSource) Channels() int { return s.decoder.Channels() }

func (s *vorbisSource) SampleRate() int { return s.decoder.SampleRate() }

func (s *vorbisSource) Read(frames []float32) (int, error) {
	for len(s.pending) == 0 {
		packet, err := s.next()
		if err != nil {
			return 0, err
		}
		if s.pending, err = s.decoder.Decode(packet); err != nil {
			return 0, fmt.Errorf("decode a vorbis packet of %d bytes: %w", len(packet), err)
		}
	}
	count := copy(frames, s.pending)
	s.pending = s.pending[count:]
	return count, nil
}
