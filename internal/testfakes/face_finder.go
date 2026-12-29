package testfakes

import (
	"image"
	"math"

	"github.com/chipskein/cade/internal/face"
)

// FakeFaceFinder finds the faces of ByShade whose key is the picture's first
// red value, so a test picks what each photo shows by its first pixel.
type FakeFaceFinder struct {
	ByShade  map[uint8][]face.Face
	FailWith error
	Searched int
}

// Find counts the picture and returns the faces of its shade.
func (f *FakeFaceFinder) Find(picture *image.RGBA) ([]face.Face, error) {
	f.Searched++
	return f.ByShade[picture.Pix[0]], f.FailWith
}

// FaceToward is a face whose vector is of length 1 with the given first
// number, the similarity to FaceToward(1).
func FaceToward(similarity float64) face.Face {
	return face.Face{Box: face.Box{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5}, Confidence: 0.9, Vector: vectorToward(similarity)}
}

func vectorToward(similarity float64) []float32 {
	vector := make([]float32, face.VectorSize)
	vector[0], vector[1] = float32(similarity), float32(math.Sqrt(1-similarity*similarity))
	return vector
}
