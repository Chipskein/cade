package videofile

import (
	"encoding/binary"
	"image"
)

// planes is a decoded picture as 8-bit luma and chroma, already cropped, with
// what is needed to turn it into RGB.
type planes struct {
	width, height int
	luma          []byte
	blue, red     []byte
	lumaStride    int
	chromaStride  int
	halfX, halfY  bool
	fullRange     bool
	colors        colorMatrix
}

// colorMatrix is how red and blue weigh in the luma.
type colorMatrix struct{ red, blue float64 }

var (
	matrixBT601  = colorMatrix{red: 0.299, blue: 0.114}
	matrixBT709  = colorMatrix{red: 0.2126, blue: 0.0722}
	matrixBT2020 = colorMatrix{red: 0.2627, blue: 0.0593}
)

// Matrix code points of ISO/IEC 23091-2.
const (
	codePointBT709       = 1
	codePointFCC         = 4
	codePointBT470BG     = 5
	codePointSMPTE170M   = 6
	codePointBT2020      = 9
	codePointBT2020Const = 10
	// hdHeight: a picture this high that does not say its matrix is taken for
	// BT.709, as players do.
	hdHeight = 720
)

func matrixOf(codePoint, height int) colorMatrix {
	switch codePoint {
	case codePointBT709:
		return matrixBT709
	case codePointFCC, codePointBT470BG, codePointSMPTE170M:
		return matrixBT601
	case codePointBT2020, codePointBT2020Const:
		return matrixBT2020
	}
	return unstatedMatrix(height)
}

func unstatedMatrix(height int) colorMatrix {
	if height >= hdHeight {
		return matrixBT709
	}
	return matrixBT601
}

const (
	// noChroma is the value of a gray picture's missing chroma.
	noChroma = 128
	// Luma goes from 16 to 235 and chroma spans 224, unless the range is full.
	studioBlack  = 16
	studioLuma   = 219
	studioChroma = 224
	fullScale    = 255
	// fixedPoint is the fraction bits of the conversion.
	fixedPoint = 16
	rgbaBytes  = 4
)

// rgbFactors is a colorMatrix in fixed point, with the range applied.
type rgbFactors struct{ black, luma, redToR, blueToG, redToG, blueToB int }

func (p planes) factors() rgbFactors {
	black, lumaScale, chromaScale := studioBlack, float64(fullScale)/studioLuma, float64(fullScale)/studioChroma
	if p.fullRange {
		black, lumaScale, chromaScale = 0, 1, 1
	}
	fixed := func(value float64) int { return int(value * (1 << fixedPoint)) }
	green := 1 - p.colors.red - p.colors.blue
	return rgbFactors{black: black, luma: fixed(lumaScale),
		redToR:  fixed(chromaScale * 2 * (1 - p.colors.red)),
		blueToB: fixed(chromaScale * 2 * (1 - p.colors.blue)),
		blueToG: fixed(chromaScale * 2 * (1 - p.colors.blue) * p.colors.blue / green),
		redToG:  fixed(chromaScale * 2 * (1 - p.colors.red) * p.colors.red / green)}
}

func (p planes) toRGBA() *image.RGBA {
	converted := image.NewRGBA(image.Rect(0, 0, p.width, p.height))
	factors := p.factors()
	for y := range p.height {
		row := converted.Pix[y*converted.Stride:]
		for x := range p.width {
			blue, red := p.chromaAt(x, y)
			factors.write(row[x*rgbaBytes:x*rgbaBytes+rgbaBytes], int(p.luma[y*p.lumaStride+x]), blue, red)
		}
	}
	return converted
}

func (p planes) chromaAt(x, y int) (blue, red int) {
	if len(p.blue) == 0 {
		return noChroma, noChroma
	}
	if p.halfX {
		x /= 2
	}
	if p.halfY {
		y /= 2
	}
	at := y*p.chromaStride + x
	return int(p.blue[at]), int(p.red[at])
}

func (f rgbFactors) write(pixel []byte, luma, blue, red int) {
	luma, blue, red = (luma-f.black)*f.luma+1<<(fixedPoint-1), blue-noChroma, red-noChroma
	pixel[0] = clamped(luma + red*f.redToR)
	pixel[1] = clamped(luma - blue*f.blueToG - red*f.redToG)
	pixel[2] = clamped(luma + blue*f.blueToB)
	pixel[3] = fullScale
}

func clamped(fixed int) byte {
	return byte(min(max(fixed>>fixedPoint, 0), fullScale))
}

const (
	byteBits     = 8
	bytesPerDeep = 2
)

// narrowed is a plane of deeper samples as 8-bit ones.
func narrowed(deep []uint16, depth int) []byte {
	plane := make([]byte, len(deep))
	for i, sample := range deep {
		plane[i] = byte(min(sample>>(depth-byteBits), fullScale))
	}
	return plane
}

// plane8 is a plane that holds native-endian 16-bit samples when depth is over
// 8, as 8-bit samples and their stride.
func plane8(plane []byte, stride, depth int) ([]byte, int) {
	if depth <= byteBits {
		return plane, stride
	}
	deep := make([]uint16, len(plane)/bytesPerDeep)
	for i := range deep {
		deep[i] = binary.NativeEndian.Uint16(plane[i*bytesPerDeep:])
	}
	return narrowed(deep, depth), stride / bytesPerDeep
}
