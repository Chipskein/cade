package face

import (
	"fmt"
	"image"
	"math"

	"github.com/chipskein/cade/internal/onnxgraph"
)

// SamePersonSimilarity is the similarity from which two faces are suggested
// as the same person; the OpenCV Zoo's value, checked by `evalFaces`.
const SamePersonSimilarity = 0.363

// VectorSize is how many numbers SFace writes for a face.
const VectorSize = 128

// sfaceOutput is the name of the network's vector.
const sfaceOutput = "fc1"

// alignedSide is the side of the square face the network learned.
const alignedSide = 112

// alignedLandmarks are where the eyes, nose and mouth sit in that square.
var alignedLandmarks = Landmarks{{38.2946, 51.6963}, {73.5318, 51.5014}, {56.0252, 71.7366}, {41.5493, 92.3655}, {70.7299, 92.2041}}

// SFace writes face vectors (https://github.com/opencv/opencv_zoo,
// Apache-2.0).
type SFace struct{ network network }

// NewSFace reads the recognizer from its ONNX file.
//
//	recognizer, err := face.NewSFace(raw)
func NewSFace(raw []byte) (*SFace, error) {
	graph, err := onnxgraph.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("load the face recognizer: %w", err)
	}
	return &SFace{network: graph}, nil
}

// Vector is the vector of the face found in picture.
func (s *SFace) Vector(picture *image.RGBA, found Detection) ([]float32, error) {
	turn, err := alignment(found.Landmarks)
	if err != nil {
		return nil, err
	}
	outputs, err := s.network.Run(alignedFace(picture, turn))
	if err != nil {
		return nil, err
	}
	vector := outputs[sfaceOutput].Values
	if len(vector) != VectorSize {
		return nil, fmt.Errorf("face vector of %d numbers, expected %d", len(vector), VectorSize)
	}
	return normalized(vector)
}

// similarityTransform turns, scales and moves points of the aligned square
// into the picture, taken as complex numbers: turn × point + move.
type similarityTransform struct{ turn, move complex128 }

func (t similarityTransform) apply(x, y float64) Point {
	at := t.turn*complex(x, y) + t.move
	return Point{X: real(at), Y: imag(at)}
}

// alignment is the transform that best places the landmarks where the
// network expects them, by least squares, inverted: for each pixel of the
// square it says where to look in the picture.
func alignment(marks Landmarks) (similarityTransform, error) {
	from, to := centerOf(marks), centerOf(alignedLandmarks)
	var matched complex128
	var spread float64
	for i, mark := range marks {
		offset := complex(mark.X, mark.Y) - from
		target := complex(alignedLandmarks[i].X, alignedLandmarks[i].Y) - to
		matched += complex(real(offset), -imag(offset)) * target
		spread += real(offset)*real(offset) + imag(offset)*imag(offset)
	}
	if spread == 0 || matched == 0 {
		return similarityTransform{}, fmt.Errorf("landmarks %v, expected five different points", marks)
	}
	turn := complex(spread, 0) / matched
	return similarityTransform{turn: turn, move: from - turn*to}, nil
}

func centerOf(marks Landmarks) complex128 {
	var sum complex128
	for _, mark := range marks {
		sum += complex(mark.X, mark.Y)
	}
	return sum / landmarkCount
}

// alignedFace is the face as the network learned it: red, green and blue
// planes from 0 to 255 of the aligned square. A face larger than the square
// is averaged over the pixels each one covers, not sampled once, which would
// turn the detail of a large photo into noise.
func alignedFace(picture *image.RGBA, place similarityTransform) onnxgraph.Tensor {
	samples := max(1, int(math.Hypot(real(place.turn), imag(place.turn))))
	input := onnxgraph.NewTensor(1, rgbChannels, alignedSide, alignedSide)
	for i := range alignedSide * alignedSide {
		color := averageAt(picture, place, i%alignedSide, i/alignedSide, samples)
		for channel, value := range color {
			input.Values[channel*alignedSide*alignedSide+i] = value / float32(samples*samples)
		}
	}
	return input
}

// averageAt sums samples × samples points spread around the pixel at x, y.
func averageAt(picture *image.RGBA, place similarityTransform, x, y, samples int) [rgbChannels]float32 {
	var sum [rgbChannels]float32
	for i := range samples * samples {
		offsetX := (float64(i%samples)+0.5)/float64(samples) - 0.5
		offsetY := (float64(i/samples)+0.5)/float64(samples) - 0.5
		addInterpolated(&sum, picture, place.apply(float64(x)+offsetX, float64(y)+offsetY))
	}
	return sum
}

// addInterpolated adds the color between the four pixels around at; outside
// the picture it is black.
func addInterpolated(sum *[rgbChannels]float32, picture *image.RGBA, at Point) {
	left, top := math.Floor(at.X), math.Floor(at.Y)
	right, below := float32(at.X-left), float32(at.Y-top)
	corners := [...]struct {
		x, y   int
		weight float32
	}{{0, 0, (1 - right) * (1 - below)}, {1, 0, right * (1 - below)}, {0, 1, (1 - right) * below}, {1, 1, right * below}}
	for _, corner := range corners {
		pixel := image.Pt(int(left)+corner.x, int(top)+corner.y)
		if !pixel.In(picture.Rect) {
			continue
		}
		color := picture.Pix[picture.PixOffset(pixel.X, pixel.Y):]
		for channel := range sum {
			sum[channel] += corner.weight * float32(color[channel])
		}
	}
}
