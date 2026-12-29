package audiofile

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/pion/opus"
	"github.com/pion/opus/pkg/oggreader"

	"github.com/chipskein/cade/internal/llm"
)

// The first packets of an Opus file.
const (
	opusName     = "OpusHead"
	opusTagsName = "OpusTags"
)

func isOpus(raw []byte) bool { return isOgg(raw, opusName) }

const (
	// opusClockHz is the rate of every time in an Opus file, whatever the
	// rate of the recording.
	opusClockHz = 48000
	// maxOpusPacket is the longest one the format allows, 120 ms.
	maxOpusPacket = llm.AudioSampleRate * 120 / 1000
	// maxOpusChannels: more need several decoders at once (surround), which
	// no voice recorder writes.
	maxOpusChannels = 2
)

// opusStream decodes to mono at the model's rate, which Opus does by itself.
type opusStream struct {
	next    PacketSource
	decoder opus.Decoder
	// skip is what the encoder added before the recording.
	skip    int
	decoded []float32
	pending []float32
}

func openOpus(raw []byte) (Stream, error) {
	packets, header, err := oggreader.NewWith(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("open ogg opus of %d bytes: %w", len(raw), err)
	}
	next := func() ([]byte, error) {
		packet, _, err := packets.ParseNextPacket()
		if errors.Is(err, io.ErrUnexpectedEOF) {
			// A recording cut short keeps what it has.
			return nil, io.EOF
		}
		return packet, err
	}
	return newOpusStream(next, int(header.Channels), int(header.PreSkip))
}

// newOpusStream decodes packets, leaving out the first skip samples, counted
// at opusClockHz.
func newOpusStream(next PacketSource, channels, skip int) (Stream, error) {
	if channels > maxOpusChannels {
		return nil, fmt.Errorf("opus of %d channels, expected at most %d", channels, maxOpusChannels)
	}
	decoder, err := opus.NewDecoderWithOutput(llm.AudioSampleRate, 1)
	if err != nil {
		return nil, fmt.Errorf("create the opus decoder: %w", err)
	}
	return &opusStream{next: next, decoder: decoder, skip: skip * llm.AudioSampleRate / opusClockHz,
		decoded: make([]float32, maxOpusPacket)}, nil
}

func (s *opusStream) Read(samples []float32) (int, error) {
	for len(s.pending) == 0 {
		if err := s.decodePacket(); err != nil {
			return 0, err
		}
	}
	count := copy(samples, s.pending)
	s.pending = s.pending[count:]
	return count, nil
}

func (s *opusStream) decodePacket() error {
	packet, err := s.next()
	if err != nil {
		return err
	}
	if len(packet) == 0 || bytes.HasPrefix(packet, []byte(opusTagsName)) {
		return nil
	}
	count, err := s.decoder.DecodeToFloat32(packet, s.decoded)
	if err != nil {
		return fmt.Errorf("decode opus packet of %d bytes: %w", len(packet), err)
	}
	skipped := min(s.skip, count)
	s.skip -= skipped
	s.pending = s.decoded[skipped:count]
	return nil
}

func (s *opusStream) Close() error { return nil }
