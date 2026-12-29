package imagefile

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
)

// orientation is how a camera held the sensor (EXIF tag 274). Phones store
// the pixels as the sensor read them, and Go's decoder ignores the tag: a
// portrait photo comes out lying down.
type orientation uint16

const (
	orientationUpright orientation = iota + 1
	orientationMirrored
	orientationUpsideDown
	orientationFlipped
	orientationTransposed
	orientationTurnedLeft
	orientationTransversed
	orientationTurnedRight
)

// isSideways says the picture's width and height are swapped.
func (o orientation) isSideways() bool { return o >= orientationTransposed }

// DecodeUpright reads raw at full size, turned the way it is meant to be
// seen: a face lying on its side is not detected (#23).
//
//	picture, err := imagefile.DecodeUpright(raw, 50_000_000)
func DecodeUpright(raw []byte, maxPixels int) (*image.RGBA, error) {
	size, err := checkedDimensions(raw, Limits{MaxPixels: maxPixels})
	if err != nil {
		return nil, err
	}
	picture, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode %d-byte image of %dx%d: %w", len(raw), size.Width, size.Height, err)
	}
	stored := image.NewRGBA(image.Rect(0, 0, size.Width, size.Height))
	draw.Draw(stored, stored.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(stored, stored.Bounds(), picture, picture.Bounds().Min, draw.Over)
	return turned(stored, orientationOf(raw)), nil
}

func turned(stored *image.RGBA, how orientation) *image.RGBA {
	if how == orientationUpright {
		return stored
	}
	width, height := stored.Rect.Dx(), stored.Rect.Dy()
	shown := image.NewRGBA(image.Rect(0, 0, width, height))
	if how.isSideways() {
		shown = image.NewRGBA(image.Rect(0, 0, height, width))
	}
	for y := range shown.Rect.Dy() {
		for x := range shown.Rect.Dx() {
			fromX, fromY := how.storedAt(x, y, width, height)
			copy(shown.Pix[shown.PixOffset(x, y):][:rgbaChannels], stored.Pix[stored.PixOffset(fromX, fromY):][:rgbaChannels])
		}
	}
	return shown
}

// storedAt is where the pixel shown at x, y is in a stored picture of
// width × height.
func (o orientation) storedAt(x, y, width, height int) (int, int) {
	right, bottom := width-1, height-1
	switch o {
	case orientationMirrored:
		return right - x, y
	case orientationUpsideDown:
		return right - x, bottom - y
	case orientationFlipped:
		return x, bottom - y
	case orientationTransposed:
		return y, x
	case orientationTurnedLeft:
		return y, bottom - x
	case orientationTransversed:
		return right - y, bottom - x
	case orientationTurnedRight:
		return right - y, x
	}
	return x, y
}

// JPEG segments and the TIFF structure EXIF keeps inside one of them.
const (
	jpegMarker      = 0xff
	jpegStartOfScan = 0xda
	jpegApp1        = 0xe1
	// segmentHeader is the marker, the segment's kind and its length.
	segmentHeader    = 4
	tiffHeaderSize   = 8
	tiffEntrySize    = 12
	tiffValueOffset  = 8
	orientationTag   = 274
	jpegStartOfImage = 2
)

var (
	jpegSignature = []byte{jpegMarker, 0xd8}
	exifSignature = []byte("Exif\x00\x00")
	littleEndian  = []byte("II")
)

// orientationOf reads the EXIF orientation of a JPEG; anything else, or a
// damaged tag, is taken as upright.
func orientationOf(raw []byte) orientation {
	if !bytes.HasPrefix(raw, jpegSignature) {
		return orientationUpright
	}
	for rest := raw[jpegStartOfImage:]; len(rest) > segmentHeader && rest[0] == jpegMarker && rest[1] != jpegStartOfScan; {
		end := 2 + int(binary.BigEndian.Uint16(rest[2:]))
		if end < segmentHeader || end > len(rest) {
			break
		}
		if tiff, isExif := bytes.CutPrefix(rest[segmentHeader:end], exifSignature); rest[1] == jpegApp1 && isExif {
			return orientationInTIFF(tiff)
		}
		rest = rest[end:]
	}
	return orientationUpright
}

func orientationInTIFF(tiff []byte) orientation {
	if len(tiff) < tiffHeaderSize {
		return orientationUpright
	}
	var order binary.ByteOrder = binary.BigEndian
	if bytes.HasPrefix(tiff, littleEndian) {
		order = binary.LittleEndian
	}
	directory := uint64(order.Uint32(tiff[4:]))
	if directory+2 > uint64(len(tiff)) {
		return orientationUpright
	}
	entries := tiff[directory+2:]
	for range order.Uint16(tiff[directory:]) {
		if len(entries) < tiffEntrySize {
			break
		}
		if order.Uint16(entries) == orientationTag {
			return validOrientation(orientation(order.Uint16(entries[tiffValueOffset:])))
		}
		entries = entries[tiffEntrySize:]
	}
	return orientationUpright
}

func validOrientation(stated orientation) orientation {
	if stated < orientationUpright || stated > orientationTurnedRight {
		return orientationUpright
	}
	return stated
}
