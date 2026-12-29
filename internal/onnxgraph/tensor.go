package onnxgraph

import (
	"fmt"
	"slices"
)

// Tensor is a dense array of 32-bit floats in row-major order; pictures are
// batch × channels × height × width, with a batch of one.
type Tensor struct {
	Shape  []int
	Values []float32
}

// NewTensor is a zeroed tensor of shape.
//
//	picture := onnxgraph.NewTensor(1, 3, 640, 640)
func NewTensor(shape ...int) Tensor {
	return Tensor{Shape: shape, Values: make([]float32, elementCount(shape))}
}

func elementCount(shape []int) int {
	count := 1
	for _, side := range shape {
		count *= side
	}
	return count
}

// pictureRank is how many dimensions a picture has.
const pictureRank = 4

// planes describes a picture tensor by its sides.
type planes struct {
	channels, height, width int
}

func (p planes) area() int { return p.height * p.width }

func (t Tensor) planes() (planes, error) {
	if len(t.Shape) != pictureRank || t.Shape[0] != 1 {
		return planes{}, fmt.Errorf("tensor of shape %v, expected 1 × channels × height × width", t.Shape)
	}
	return planes{t.Shape[1], t.Shape[2], t.Shape[3]}, nil
}

// channelSpan is how many values each channel (dimension 1) has.
func (t Tensor) channelSpan() (channels, span int, err error) {
	if len(t.Shape) < 2 || t.Shape[0] != 1 {
		return 0, 0, fmt.Errorf("tensor of shape %v, expected 1 × channels × …", t.Shape)
	}
	return t.Shape[1], elementCount(t.Shape[2:]), nil
}

// reshaped is t with another shape over the same values; one side may be -1,
// worked out from the others, and a 0 copies the side of t.
func (t Tensor) reshaped(wanted []int) (Tensor, error) {
	shape := slices.Clone(wanted)
	free, known := -1, 1
	for i, side := range shape {
		if side == 0 && i < len(t.Shape) {
			shape[i] = t.Shape[i]
		}
		if side == -1 {
			free = i
			continue
		}
		known *= shape[i]
	}
	if free >= 0 && known > 0 {
		shape[free] = len(t.Values) / known
	}
	if elementCount(shape) != len(t.Values) {
		return Tensor{}, fmt.Errorf("reshape %v to %v: %d values, expected the same count", t.Shape, wanted, len(t.Values))
	}
	return Tensor{Shape: shape, Values: t.Values}, nil
}
