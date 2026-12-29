package audiofile

import (
	"errors"
	"testing"
)

func TestAnMP4WithoutAACIsRefused(t *testing.T) {
	raw := append(mp4Box("ftyp", []byte("isom")), mp4Box("moov", mp4Box("trak", nil))...)
	if _, err := (DecoderReader{}).Open(raw); !errors.Is(err, errNoAACTrack) {
		t.Fatalf("expected %v, got %v", errNoAACTrack, err)
	}
}
