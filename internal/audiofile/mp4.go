package audiofile

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/gen2brain/aac"
)

const (
	fileTypeName = "ftyp"
	// aacSampleEntryBytes is the audio entry before the boxes it holds.
	aacSampleEntryBytes = 28
)

func isMP4(raw []byte) bool {
	return len(raw) >= boxHeaderBytes && string(raw[boxNameAt:boxHeaderBytes]) == fileTypeName
}

var errNoAACTrack = errors.New("no AAC track in the MP4 file")

func openMP4(raw []byte) (Stream, error) {
	for _, track := range boxesIn(childAt(raw, "moov")) {
		if track.name != "trak" {
			continue
		}
		table := childAt(track.content, "mdia", "minf", "stbl")
		config, found := aacConfigOf(childAt(table, "stsd"))
		if !found {
			continue
		}
		units, err := accessUnits(raw, table)
		if err != nil {
			return nil, err
		}
		return openAAC(config, listedPackets(units))
	}
	return nil, fmt.Errorf("open an MP4 of %d bytes: %w", len(raw), errNoAACTrack)
}

// listedPackets gives units one by one.
func listedPackets(units [][]byte) PacketSource {
	return func() ([]byte, error) {
		if len(units) == 0 {
			return nil, io.EOF
		}
		unit := units[0]
		units = units[1:]
		return unit, nil
	}
}

func openAAC(config []byte, next PacketSource) (Stream, error) {
	parsed, err := aac.ParseConfig(config)
	if err != nil {
		return nil, fmt.Errorf("read the AAC settings %x: %w", config, err)
	}
	decoder, err := aac.NewDecoder(parsed)
	if err != nil {
		return nil, fmt.Errorf("create the AAC decoder: %w", err)
	}
	source := &aacSource{decoder: decoder, next: next}
	// Only the first unit tells a decoder of HE-AAC its real rate and channels.
	if err := source.decodeUnit(); err != nil {
		return nil, err
	}
	return newConvertedStream(source)
}

// aacSource decodes the access units of a track in order.
type aacSource struct {
	decoder *aac.Decoder
	next    PacketSource
	decoded []float32
	pending []float32
}

func (s *aacSource) Channels() int { return s.decoder.Config().Channels }

// SampleRate is the core rate, doubled when the file has the high band of
// HE-AAC.
func (s *aacSource) SampleRate() int {
	if config := s.decoder.Config(); config.SBR {
		return config.ExtSampleRate
	}
	return s.decoder.Config().SampleRate
}

func (s *aacSource) Read(frames []float32) (int, error) {
	for len(s.pending) == 0 {
		if err := s.decodeUnit(); err != nil {
			return 0, err
		}
	}
	count := copy(frames, s.pending)
	s.pending = s.pending[count:]
	return count, nil
}

func (s *aacSource) decodeUnit() error {
	unit, err := s.next()
	if err != nil {
		return err
	}
	decoded, err := s.decoder.Decode(s.decoded[:0], unit)
	if err != nil {
		return fmt.Errorf("decode an AAC unit of %d bytes: %w", len(unit), err)
	}
	s.decoded, s.pending = decoded, decoded
	return nil
}

// Descriptor tags of the esds box, nested in this order.
const (
	tagElementaryStream = 0x03
	tagDecoderConfig    = 0x04
	tagDecoderSpecific  = 0x05
	// What each holds before the next one: an id and flags; the codec, buffer
	// size and bit rates.
	elementaryStreamBytes = 3
	decoderConfigBytes    = 13
)

// aacConfigOf reads the AudioSpecificConfig of a track from its stsd box.
func aacConfigOf(descriptions []byte) ([]byte, bool) {
	if len(descriptions) < 2*versionBytes {
		return nil, false
	}
	entry := childAt(descriptions[2*versionBytes:], "mp4a")
	if len(entry) < aacSampleEntryBytes {
		return nil, false
	}
	return aacConfigIn(childAt(entry[aacSampleEntryBytes:], "esds"))
}

// aacConfigIn reads the AudioSpecificConfig from the content of an esds box.
func aacConfigIn(esds []byte) ([]byte, bool) {
	if len(esds) < versionBytes {
		return nil, false
	}
	stream := descriptor(esds[versionBytes:], tagElementaryStream, elementaryStreamBytes)
	decoder := descriptor(stream, tagDecoderConfig, decoderConfigBytes)
	config := descriptor(decoder, tagDecoderSpecific, 0)
	return bytes.Clone(config), len(config) > 0
}

// descriptor is the content of the descriptor tag at the start of raw, past
// its first skip bytes. Its size takes up to four bytes of seven bits each.
func descriptor(raw []byte, tag byte, skip int) []byte {
	const (
		maxSizeBytes = 4
		moreBytes    = 0x80
	)
	if len(raw) == 0 || raw[0] != tag {
		return nil
	}
	size, at := 0, 1
	for ; at < len(raw) && at <= maxSizeBytes; at++ {
		size = size<<7 | int(raw[at]&^moreBytes)
		if raw[at]&moreBytes == 0 {
			at++
			break
		}
	}
	end := at + size
	if at+skip > end || end > len(raw) {
		return nil
	}
	return raw[at+skip : end]
}
