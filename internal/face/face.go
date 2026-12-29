// Package face finds the faces in a picture and turns each into a vector
// that is close to those of the same person (#23), with YuNet and SFace from
// the OpenCV Zoo. A vector is biometric data (PRIVACY): this package only
// computes it, and says nothing about who a face belongs to.
package face

import (
	"fmt"
	"image"
	"math"
)

// Point is a position in a picture, in pixels.
type Point struct{ X, Y float64 }

// Box is where a face is, in pixels; it may pass the picture's border.
type Box struct{ X, Y, Width, Height float64 }

func (b Box) area() float64 { return b.Width * b.Height }

// overlap is the shared area of two boxes over the area they cover together.
func (b Box) overlap(other Box) float64 {
	width := min(b.X+b.Width, other.X+other.Width) - max(b.X, other.X)
	height := min(b.Y+b.Height, other.Y+other.Height) - max(b.Y, other.Y)
	if width <= 0 || height <= 0 {
		return 0
	}
	shared := width * height
	return shared / (b.area() + other.area() - shared)
}

// samePlaceOverlap is more than two people's faces share, and less than two
// searches of one picture find.
const samePlaceOverlap = 0.5

// SamePlace reports whether both boxes are of one face of the same picture,
// searched on two computers.
func (b Box) SamePlace(other Box) bool { return b.overlap(other) >= samePlaceOverlap }

// landmarkCount is the eyes, the nose and the corners of the mouth.
const landmarkCount = 5

// Landmarks are, as seen in the picture from left to right: both eyes, the
// nose and both corners of the mouth.
type Landmarks [landmarkCount]Point

// Detection is one face found in a picture; Confidence goes up to 1.
type Detection struct {
	Box        Box
	Landmarks  Landmarks
	Confidence float64
}

// Detector finds the faces of a picture, the surest first.
type Detector interface {
	Detect(picture *image.RGBA) ([]Detection, error)
}

// Recognizer turns a detected face into a vector of length 1.
type Recognizer interface {
	Vector(picture *image.RGBA, found Detection) ([]float32, error)
}

// Face is a face as cade keeps it: Box is in fractions of the picture's
// sides, so it holds at any size.
type Face struct {
	Box        Box
	Confidence float64
	Vector     []float32
}

// Finder finds the faces of pictures and their vectors.
type Finder struct {
	detector   Detector
	recognizer Recognizer
}

// NewFinder joins a detector and a recognizer.
//
//	faces, err := face.NewFinder(yunet, sface).Find(picture)
func NewFinder(detector Detector, recognizer Recognizer) Finder {
	return Finder{detector: detector, recognizer: recognizer}
}

// Find lists the faces of picture, from left to right, so a number names the
// same face each time the picture is shown.
func (f Finder) Find(picture *image.RGBA) ([]Face, error) {
	found, err := f.detector.Detect(picture)
	if err != nil {
		return nil, fmt.Errorf("detect faces in a picture of %v: %w", picture.Rect.Size(), err)
	}
	sortLeftToRight(found)
	faces := make([]Face, 0, len(found))
	for _, detection := range found {
		vector, err := f.recognizer.Vector(picture, detection)
		if err != nil {
			return nil, fmt.Errorf("vector of the face at %+v: %w", detection.Box, err)
		}
		faces = append(faces, Face{Box: relativeTo(detection.Box, picture.Rect), Confidence: detection.Confidence, Vector: vector})
	}
	return faces, nil
}

func relativeTo(box Box, picture image.Rectangle) Box {
	width, height := float64(picture.Dx()), float64(picture.Dy())
	return Box{X: box.X / width, Y: box.Y / height, Width: box.Width / width, Height: box.Height / height}
}

// Similarity is the cosine between two vectors of length 1: 1 is the same
// picture, near 0 is unrelated people.
//
//	if face.Similarity(a, b) >= face.SamePersonSimilarity { ... }
func Similarity(a, b []float32) float64 {
	var sum float64
	for i := range min(len(a), len(b)) {
		sum += float64(a[i]) * float64(b[i])
	}
	return sum
}

// normalized is vector scaled to length 1.
func normalized(vector []float32) ([]float32, error) {
	length := math.Sqrt(Similarity(vector, vector))
	if length == 0 || math.IsNaN(length) || math.IsInf(length, 0) {
		return nil, fmt.Errorf("vector of length %v, expected a positive one", length)
	}
	scaled := make([]float32, len(vector))
	for i, value := range vector {
		scaled[i] = float32(float64(value) / length)
	}
	return scaled, nil
}
