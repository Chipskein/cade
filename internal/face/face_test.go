package face

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/onnxgraph"
)

// FakeNetwork answers every picture with fixed outputs, sized for the
// picture by Answer, and records what it was given.
type FakeNetwork struct {
	Answer func(input onnxgraph.Tensor) map[string]onnxgraph.Tensor
	Inputs []onnxgraph.Tensor
}

func (f *FakeNetwork) Run(input onnxgraph.Tensor) (map[string]onnxgraph.Tensor, error) {
	f.Inputs = append(f.Inputs, input)
	return f.Answer(input), nil
}

// emptyGrids are detector outputs that see no face.
func emptyGrids(input onnxgraph.Tensor) map[string]onnxgraph.Tensor {
	outputs := map[string]onnxgraph.Tensor{}
	for suffix, stride := range map[string]int{"_8": 8, "_16": 16, "_32": 32} {
		cells := input.Shape[2] / stride * (input.Shape[3] / stride)
		for kind, values := range map[string]int{"cls": 1, "obj": 1, "bbox": boxValues, "kps": landmarkValues} {
			outputs[kind+suffix] = onnxgraph.NewTensor(1, cells, values)
		}
	}
	return outputs
}

// sees marks a face of stride 32 at cell, 64 pixels wide and tall, centered
// on the cell's corner.
func sees(outputs map[string]onnxgraph.Tensor, cell int, score float32) {
	outputs["cls_32"].Values[cell], outputs["obj_32"].Values[cell] = score, score
	outputs["bbox_32"].Values[cell*boxValues+2] = float32(math.Ln2)
	outputs["bbox_32"].Values[cell*boxValues+3] = float32(math.Ln2)
	outputs["kps_32"].Values[cell*landmarkValues] = 0.5
}

func blank(width, height int) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, width, height)) }

func TestDetectReadsTheGridInPicturePixels(t *testing.T) {
	network := &FakeNetwork{Answer: func(input onnxgraph.Tensor) map[string]onnxgraph.Tensor {
		outputs := emptyGrids(input)
		sees(outputs, 20*2+5, 0.95) // row 2, column 5 of a grid 20 wide
		return outputs
	}}
	found, err := (&YuNet{network: network}).Detect(blank(1280, 960))
	if err != nil || len(found) != 1 {
		t.Fatalf("found %+v, %v; want one face", found, err)
	}
	want := Box{X: (5*32 - 32) * 2, Y: (2*32 - 32) * 2, Width: 128, Height: 128}
	if got := found[0].Box; math.Abs(got.X-want.X) > 0.01 || math.Abs(got.Y-want.Y) > 0.01 || math.Abs(got.Width-want.Width) > 0.01 {
		t.Errorf("box = %+v, want %+v in the original pixels", got, want)
	}
	if mark := found[0].Landmarks[0]; mark != (Point{X: 5.5 * 32 * 2, Y: 2 * 32 * 2}) {
		t.Errorf("first landmark = %+v", mark)
	}
	if shape := network.Inputs[0].Shape; shape[2] != 480 || shape[3] != 640 {
		t.Errorf("input shape = %v, want the longer side at 640", shape)
	}
}

func TestDetectKeepsOneBoxPerFaceTheSurest(t *testing.T) {
	network := &FakeNetwork{Answer: func(input onnxgraph.Tensor) map[string]onnxgraph.Tensor {
		outputs := emptyGrids(input)
		sees(outputs, 0, 0.92)
		sees(outputs, 1, 0.99) // half over the first
		sees(outputs, 9, 0.95) // apart
		sees(outputs, 15, 0.5) // not a face
		return outputs
	}}
	found, err := (&YuNet{network: network}).Detect(blank(640, 640))
	if err != nil || len(found) != 2 || found[0].Confidence < 0.98 || math.Abs(found[1].Box.X-(9*32-32)) > 0.01 {
		t.Fatalf("found %+v, %v; want the surest of the two that overlap and the one apart", found, err)
	}
}

func TestDetectLooksAgainForACloseUp(t *testing.T) {
	network := &FakeNetwork{Answer: func(input onnxgraph.Tensor) map[string]onnxgraph.Tensor {
		outputs := emptyGrids(input)
		if input.Shape[3] == 320 {
			sees(outputs, 12, 0.95)
		}
		return outputs
	}}
	found, err := (&YuNet{network: network}).Detect(blank(640, 640))
	if err != nil || len(found) != 1 || len(network.Inputs) != 2 {
		t.Fatalf("found %+v in %d searches, %v; want the face of the second, smaller one", found, len(network.Inputs), err)
	}
}

func TestDetectorInputIsBlueGreenRedPaddedToABlock(t *testing.T) {
	network := &FakeNetwork{Answer: emptyGrids}
	picture := blank(40, 20)
	picture.SetRGBA(0, 0, color.RGBA{R: 1, G: 2, B: 3, A: 255})
	if _, err := (&YuNet{network: network}).Detect(picture); err != nil {
		t.Fatal(err)
	}
	input := network.Inputs[0]
	if input.Shape[2] != 32 || input.Shape[3] != 64 || input.Values[0] != 3 || input.Values[32*64] != 2 || input.Values[2*32*64] != 1 {
		t.Fatalf("shape %v starts with %v, want 32×64 planes of blue, green and red", input.Shape, input.Values[0])
	}
}

func TestDetectRefusesAnotherNetwork(t *testing.T) {
	network := &FakeNetwork{Answer: func(onnxgraph.Tensor) map[string]onnxgraph.Tensor { return nil }}
	if _, err := (&YuNet{network: network}).Detect(blank(64, 64)); err == nil || !strings.Contains(err.Error(), "stride 8") {
		t.Fatalf("err = %v, want the missing grid named", err)
	}
}

func vectorNetwork(first, second float32) *FakeNetwork {
	return &FakeNetwork{Answer: func(onnxgraph.Tensor) map[string]onnxgraph.Tensor {
		vector := onnxgraph.NewTensor(1, VectorSize)
		vector.Values[0], vector.Values[1] = first, second
		return map[string]onnxgraph.Tensor{sfaceOutput: vector}
	}}
}

// placed are the aligned landmarks turned a quarter, doubled and moved, as
// in a photo of a tilted head.
func placed() Landmarks {
	var marks Landmarks
	for i, mark := range alignedLandmarks {
		marks[i] = Point{X: 300 - 2*mark.Y, Y: 50 + 2*mark.X}
	}
	return marks
}

func TestAlignmentUndoesTheTurnOfTheHead(t *testing.T) {
	place, err := alignment(placed())
	if err != nil {
		t.Fatal(err)
	}
	if at := place.apply(10, 20); math.Abs(at.X-260) > 0.01 || math.Abs(at.Y-70) > 0.01 {
		t.Fatalf("aligned (10, 20) comes from %+v, want (260, 70)", at)
	}
	if _, err := alignment(Landmarks{}); err == nil {
		t.Fatal("expected landmarks in one point refused")
	}
}

func TestVectorSeesTheAlignedFaceInRedGreenBlue(t *testing.T) {
	picture := blank(400, 400)
	for i := 0; i < len(picture.Pix); i += 4 {
		copy(picture.Pix[i:], []byte{10, 20, 30, 255})
	}
	network := vectorNetwork(3, 4)
	vector, err := (&SFace{network: network}).Vector(picture, Detection{Landmarks: placed()})
	if err != nil || len(vector) != VectorSize || math.Abs(float64(vector[0])-0.6) > 1e-6 || math.Abs(float64(vector[1])-0.8) > 1e-6 {
		t.Fatalf("vector starts %v, %v; want it scaled to length 1", vector[:2], err)
	}
	center := alignedSide*alignedSide/2 + alignedSide/2
	for channel, want := range []float64{10, 20, 30} {
		if got := network.Inputs[0].Values[channel*alignedSide*alignedSide+center]; math.Abs(float64(got)-want) > 0.01 {
			t.Errorf("channel %d = %v, want %v", channel, got, want)
		}
	}
	if _, err := (&SFace{network: vectorNetwork(0, 0)}).Vector(picture, Detection{Landmarks: placed()}); err == nil {
		t.Error("expected a vector of zeros refused")
	}
}

// FakeDetector finds the same faces in every picture.
type FakeDetector struct{ Found []Detection }

func (f FakeDetector) Detect(*image.RGBA) ([]Detection, error) { return f.Found, nil }

func TestFindNumbersFacesFromTheLeftInFractions(t *testing.T) {
	right := Detection{Box: Box{X: 100, Y: 10, Width: 20, Height: 40}, Landmarks: placed(), Confidence: 0.99}
	left := Detection{Box: Box{X: 20, Y: 10, Width: 20, Height: 40}, Landmarks: placed(), Confidence: 0.91}
	faces, err := NewFinder(FakeDetector{Found: []Detection{right, left}}, &SFace{network: vectorNetwork(1, 0)}).Find(blank(200, 100))
	if err != nil || len(faces) != 2 {
		t.Fatalf("faces = %+v, %v", faces, err)
	}
	if faces[0].Box != (Box{X: 0.1, Y: 0.1, Width: 0.1, Height: 0.4}) || faces[0].Confidence != 0.91 || Similarity(faces[0].Vector, faces[1].Vector) != 1 {
		t.Fatalf("first face = %+v, want the one on the left as fractions", faces[0])
	}
}

func TestSamePlaceForgivesASmallDifference(t *testing.T) {
	box := Box{X: 0.1, Y: 0.1, Width: 0.2, Height: 0.2}
	if !box.SamePlace(Box{X: 0.11, Y: 0.1, Width: 0.2, Height: 0.21}) {
		t.Error("expected two searches of one face to match")
	}
	if box.SamePlace(Box{X: 0.25, Y: 0.1, Width: 0.2, Height: 0.2}) {
		t.Error("expected a neighbor's face apart")
	}
}
