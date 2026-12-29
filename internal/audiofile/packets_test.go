package audiofile

import (
	"errors"
	"testing"
)

func noPackets() ([]byte, error) { panic("read a packet of a track that cannot be opened") }

func TestOpenTrackRefusesWhatItCannotDecode(t *testing.T) {
	if _, err := OpenTrack("A_DTS", nil, noPackets); !errors.Is(err, ErrUnsupportedCodec) {
		t.Errorf("unknown codec: %v", err)
	}
	for codec := range trackCodecs {
		if _, err := OpenTrack(codec, []byte{2}, noPackets); err == nil {
			t.Errorf("%s opened without its settings", codec)
		}
	}
}

func TestOpenTrackContainsAPanic(t *testing.T) {
	// Valid AAC settings, so the first packet is asked for.
	if _, err := OpenTrack("A_AAC", []byte{0x11, 0x90}, noPackets); !errors.Is(err, ErrDecoderPanic) {
		t.Errorf("error = %v", err)
	}
}

func TestLacedPacketsAddUpTheirSizes(t *testing.T) {
	raw := append([]byte{2, 255, 1, 2}, make([]byte, 256+2+3)...)
	packets, err := lacedPackets(raw)
	if err != nil || len(packets) != 3 || len(packets[0]) != 256 || len(packets[1]) != 2 || len(packets[2]) != 3 {
		t.Errorf("%d packets, %v", len(packets), err)
	}
	for _, bad := range [][]byte{nil, {1}, {1, 255}, {1, 9, 0}} {
		if _, err := lacedPackets(bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}
