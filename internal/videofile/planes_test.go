package videofile

import (
	"image/color"
	"testing"
)

func grayPlanes(luma byte, full bool) planes {
	return planes{width: 2, height: 2, luma: []byte{luma, luma, luma, luma}, lumaStride: 2, fullRange: full, colors: matrixBT709}
}

func TestLumaRangeDecidesBlackAndWhite(t *testing.T) {
	cases := []struct {
		luma byte
		full bool
		want uint8
	}{{16, false, 0}, {235, false, 255}, {0, true, 0}, {255, true, 255}, {16, true, 16}}
	for _, c := range cases {
		if got := grayPlanes(c.luma, c.full).toRGBA().RGBAAt(1, 1); got != (color.RGBA{c.want, c.want, c.want, 255}) {
			t.Errorf("luma %d (full range %v) = %v, want %d", c.luma, c.full, got, c.want)
		}
	}
}

func TestChromaIsReadAtHalfSize(t *testing.T) {
	picture := planes{width: 4, height: 2, luma: []byte{81, 81, 41, 41, 81, 81, 41, 41}, lumaStride: 4,
		blue: []byte{90, 240}, red: []byte{240, 110}, chromaStride: 2, halfX: true, halfY: true, colors: matrixBT601}
	converted := picture.toRGBA()
	if left := converted.RGBAAt(1, 1); left.R < 250 || left.B > 5 {
		t.Errorf("left = %v, want red", left)
	}
	if right := converted.RGBAAt(3, 1); right.B < 250 || right.R > 5 {
		t.Errorf("right = %v, want blue", right)
	}
}

func TestDeepSamplesBecomeEightBits(t *testing.T) {
	if got := narrowed([]uint16{0, 512, 1023, 5000}, 10); got[0] != 0 || got[1] != 128 || got[2] != 255 || got[3] != 255 {
		t.Errorf("narrowed = %v", got)
	}
	if plane, stride := plane8([]byte{1, 2, 3}, 3, 8); len(plane) != 3 || stride != 3 {
		t.Errorf("8-bit plane changed: %v, stride %d", plane, stride)
	}
	if plane, stride := plane8(make([]byte, 8), 4, 10); len(plane) != 4 || stride != 2 {
		t.Errorf("10-bit plane = %v, stride %d", plane, stride)
	}
}

func TestUnstatedMatrixDependsOnTheHeight(t *testing.T) {
	const unspecified = 2
	if matrixOf(unspecified, 1080) != matrixBT709 || matrixOf(unspecified, 480) != matrixBT601 || matrixOf(codePointBT2020, 480) != matrixBT2020 {
		t.Error("wrong matrix")
	}
}
