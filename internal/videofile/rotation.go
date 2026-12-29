package videofile

import (
	"encoding/binary"
	"image"
	"io"
)

// A phone records in one orientation and says in the file how to turn the
// picture, in the matrix of the track header (ISO/IEC 14496-12, 8.3.2). The
// demuxer does not read it, and a sideways picture is misread by the model.

// quarterTurns is how many times a picture is turned 90° clockwise to be shown.
type quarterTurns int

const (
	mp4BoxHeader = 8
	// mp4LongHeader is a header whose size takes 64 bits, marked by size 1.
	mp4LongHeader = 16
	mp4LongMark   = 1
	mp4RestMark   = 0

	// The track header: where its id and matrix are, by its version.
	trackHeaderBytes = 96
	idAt             = 12
	idAtV1           = 20
	matrixAt         = 40
	matrixAtV1       = 52
	matrixNumber     = 4

	fixedOne = 1 << 16
)

// matrixTurns are the first four numbers of the matrix (a, b, c, d) for each
// turn; any other, as a mirrored one, is left as it is.
var matrixTurns = map[[4]int32]quarterTurns{
	{0, fixedOne, -fixedOne, 0}:  1,
	{-fixedOne, 0, 0, -fixedOne}: 2,
	{0, -fixedOne, fixedOne, 0}:  3,
}

// span is a stretch of a file.
type span struct{ from, to int64 }

// mp4Turns reads how the track with this id is turned; 0 when nothing says.
func mp4Turns(file io.ReaderAt, size int64, trackID uint32) quarterTurns {
	for _, movie := range boxesNamed(file, span{0, size}, "moov") {
		for _, track := range boxesNamed(file, movie, "trak") {
			for _, header := range boxesNamed(file, track, "tkhd") {
				if turns, same := headerTurns(file, header, trackID); same {
					return turns
				}
			}
		}
	}
	return 0
}

// boxesNamed are the contents of the boxes called name directly inside within.
func boxesNamed(file io.ReaderAt, within span, name string) []span {
	var found []span
	header := make([]byte, mp4LongHeader)
	for at := within.from; at+mp4BoxHeader <= within.to; {
		if count, _ := file.ReadAt(header, at); count < mp4BoxHeader {
			break
		}
		content, next := at+mp4BoxHeader, at+int64(binary.BigEndian.Uint32(header))
		switch next - at {
		case mp4LongMark:
			content, next = at+mp4LongHeader, at+int64(binary.BigEndian.Uint64(header[mp4BoxHeader:]))
		case mp4RestMark:
			next = within.to
		}
		if next < content || next > within.to {
			break
		}
		if string(header[boxNameAt:mp4BoxHeader]) == name {
			found = append(found, span{content, next})
		}
		at = next
	}
	return found
}

func headerTurns(file io.ReaderAt, header span, trackID uint32) (turns quarterTurns, same bool) {
	raw := make([]byte, min(trackHeaderBytes, header.to-header.from))
	if _, err := file.ReadAt(raw, header.from); err != nil && err != io.EOF {
		return 0, false
	}
	id, matrix := idAt, matrixAt
	if len(raw) > 0 && raw[0] == 1 {
		id, matrix = idAtV1, matrixAtV1
	}
	// a, b, u, c, d: the third number is the perspective.
	numbers := make([]int32, 0, 5)
	for at := matrix; at+matrixNumber <= len(raw) && len(numbers) < cap(numbers); at += matrixNumber {
		numbers = append(numbers, int32(binary.BigEndian.Uint32(raw[at:])))
	}
	if len(numbers) < cap(numbers) || binary.BigEndian.Uint32(raw[id:]) != trackID {
		return 0, false
	}
	return matrixTurns[[4]int32{numbers[0], numbers[1], numbers[3], numbers[4]}], true
}

// turned is picture turned clockwise.
func turned(picture *image.RGBA, turns quarterTurns) *image.RGBA {
	if turns == 0 {
		return picture
	}
	width, height := picture.Bounds().Dx(), picture.Bounds().Dy()
	size := image.Rect(0, 0, height, width)
	if turns == 2 {
		size = image.Rect(0, 0, width, height)
	}
	result := image.NewRGBA(size)
	for y := range height {
		for x := range width {
			toX, toY := turnedPoint(x, y, width, height, turns)
			copy(result.Pix[result.PixOffset(toX, toY):], picture.Pix[picture.PixOffset(x, y):][:rgbaBytes])
		}
	}
	return result
}

func turnedPoint(x, y, width, height int, turns quarterTurns) (toX, toY int) {
	switch turns {
	case 1:
		return height - 1 - y, x
	case 2:
		return width - 1 - x, height - 1 - y
	}
	return y, width - 1 - x
}
