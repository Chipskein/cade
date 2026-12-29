package imagefile

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

const maxTestPixels = 1 << 20

// marked is a white 48 × 32 picture with a black top-left quarter.
func marked() *image.NRGBA {
	picture := filled(48, 32, color.White)
	for y := range 16 {
		for x := range 24 {
			picture.Set(x, y, color.Black)
		}
	}
	return picture
}

// photo is marked as a JPEG whose EXIF states how, in either byte order.
func photo(t *testing.T, how orientation, order binary.AppendByteOrder, mark string) []byte {
	t.Helper()
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, marked(), nil); err != nil {
		t.Fatal(err)
	}
	tiff := order.AppendUint32(order.AppendUint16([]byte(mark), 42), tiffHeaderSize)
	tiff = order.AppendUint16(tiff, 1)
	tiff = order.AppendUint32(order.AppendUint16(order.AppendUint16(tiff, orientationTag), 3), 1)
	tiff = order.AppendUint16(order.AppendUint16(tiff, uint16(how)), 0)
	segment := append(bytes.Clone(exifSignature), tiff...)
	header := binary.BigEndian.AppendUint16([]byte{jpegMarker, jpegApp1}, uint16(len(segment)+2))
	return bytes.Join([][]byte{jpegSignature, header, segment, encoded.Bytes()[len(jpegSignature):]}, nil)
}

// darkCorner names the corner that is black.
func darkCorner(picture *image.RGBA) string {
	right, bottom := picture.Rect.Dx()-4, picture.Rect.Dy()-4
	corners := map[string]image.Point{"top left": {X: 4, Y: 4}, "top right": {X: right, Y: 4}, "bottom left": {X: 4, Y: bottom}, "bottom right": {X: right, Y: bottom}}
	for name, at := range corners {
		if picture.RGBAAt(at.X, at.Y).R < 64 {
			return name
		}
	}
	return "none"
}

func TestDecodeUprightTurnsThePhoto(t *testing.T) {
	cases := map[orientation]string{orientationUpright: "top left", orientationMirrored: "top right", orientationUpsideDown: "bottom right",
		orientationFlipped: "bottom left", orientationTransposed: "top left", orientationTurnedLeft: "top right",
		orientationTransversed: "bottom right", orientationTurnedRight: "bottom left", 9: "top left"}
	for how, want := range cases {
		for mark, order := range map[string]binary.AppendByteOrder{"II": binary.LittleEndian, "MM": binary.BigEndian} {
			picture, err := DecodeUpright(photo(t, how, order, mark), maxTestPixels)
			if err != nil {
				t.Fatal(err)
			}
			wide := picture.Rect.Dx() == 48
			if got := darkCorner(picture); got != want || wide == (validOrientation(how)).isSideways() {
				t.Errorf("orientation %d (%s): %v with the %s dark, want %s", how, mark, picture.Rect, got, want)
			}
		}
	}
}

func TestDecodeUprightReadsAPictureWithoutEXIF(t *testing.T) {
	picture, err := DecodeUpright(encodedPNG(t, marked()), maxTestPixels)
	if err != nil || darkCorner(picture) != "top left" {
		t.Fatalf("got %v, %v; want the picture as stored", picture, err)
	}
	if _, err := DecodeUpright(encodedPNG(t, marked()), 100); err == nil {
		t.Fatal("expected a picture above the pixel limit refused")
	}
}

func TestOrientationOfDamagedEXIFIsUpright(t *testing.T) {
	whole := photo(t, orientationTurnedLeft, binary.LittleEndian, "II")
	// The value ends at byte 34: two of the image, a 4-byte header, "Exif",
	// the 8-byte TIFF header, the count and the entry up to its value.
	for size := range 34 {
		if got := orientationOf(whole[:size]); got != orientationUpright {
			t.Errorf("first %d bytes: orientation %d, want upright", size, got)
		}
	}
}
