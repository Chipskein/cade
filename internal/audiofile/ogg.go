package audiofile

import (
	"bytes"
	"fmt"

	"github.com/jfreymuth/oggvorbis"
)

// An ogg file names its codec right after the first page's header.
const (
	oggName        = "OggS"
	oggCodecNameAt = 28
	vorbisName     = "\x01vorbis"
)

func isOgg(raw []byte, codec string) bool {
	return bytes.HasPrefix(raw, []byte(oggName)) && len(raw) > oggCodecNameAt && bytes.HasPrefix(raw[oggCodecNameAt:], []byte(codec))
}

func isVorbis(raw []byte) bool { return isOgg(raw, vorbisName) }

func openVorbis(raw []byte) (Stream, error) {
	reader, err := oggvorbis.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("open ogg vorbis of %d bytes: %w", len(raw), err)
	}
	return newConvertedStream(reader)
}
