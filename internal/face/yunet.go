package face

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/chipskein/cade/internal/imagefile"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/onnxgraph"
)

// network is what the models need from onnxgraph.Graph.
type network interface {
	Run(input onnxgraph.Tensor) (map[string]onnxgraph.Tensor, error)
}

// detectionSides are the sizes a picture is searched at, by its longer side.
// YuNet learned faces of 10 to 300 pixels: 640 keeps those of a group, and a
// close-up, too large for it there, is found in the smaller one.
var detectionSides = []int{640, 320}

// Detection thresholds. The OpenCV Zoo suggests 0.9, which missed the small
// faces of group photos (0.81 to 0.89); the suite's pictures without faces
// give none even at 0.5.
const (
	minConfidence = 0.8
	// maxOverlap is how much two boxes may share before being one face.
	maxOverlap = 0.3
)

// yunetStrides are the pixels between the cells of each output grid.
var yunetStrides = []int{8, 16, 32}

// yunetBlock is what the input's sides must be multiples of.
const yunetBlock = 32

// Values per cell in the outputs that have more than one.
const (
	boxValues      = 4
	landmarkValues = 2 * landmarkCount
)

// YuNet detects faces (https://github.com/opencv/opencv_zoo, MIT).
type YuNet struct{ network network }

// NewYuNet reads the detector from its ONNX file.
//
//	detector, err := face.NewYuNet(raw)
func NewYuNet(raw []byte) (*YuNet, error) {
	graph, err := onnxgraph.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("load the face detector: %w", err)
	}
	return &YuNet{network: graph}, nil
}

// Detect lists the faces of picture, the surest first.
func (y *YuNet) Detect(picture *image.RGBA) ([]Detection, error) {
	for _, side := range detectionSides {
		found, err := y.detectAt(picture, side)
		if err != nil || len(found) > 0 {
			return found, err
		}
	}
	return nil, nil
}

func (y *YuNet) detectAt(picture *image.RGBA, side int) ([]Detection, error) {
	scaled := imagefile.Scaled(picture, side)
	input := yunetInput(scaled)
	outputs, err := y.network.Run(input)
	if err != nil {
		return nil, err
	}
	var candidates []Detection
	for _, stride := range yunetStrides {
		grid, err := gridOf(outputs, stride, input.Shape)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, grid.detections()...)
	}
	found := withoutRepeats(candidates)
	for i := range found {
		found[i] = found[i].enlarged(float64(picture.Rect.Dx())/float64(scaled.Width), float64(picture.Rect.Dy())/float64(scaled.Height))
	}
	return found, nil
}

// yunetInput is the picture as the network learned it: blue, green and red
// planes from 0 to 255, black on the right and below up to a whole block.
func yunetInput(picture llm.RGBImage) onnxgraph.Tensor {
	width, height := roundUp(picture.Width), roundUp(picture.Height)
	input := onnxgraph.NewTensor(1, rgbChannels, height, width)
	for y := range picture.Height {
		for x := range picture.Width {
			pixel := picture.Pixels[(y*picture.Width+x)*rgbChannels:]
			for channel := range rgbChannels {
				input.Values[((rgbChannels-1-channel)*height+y)*width+x] = float32(pixel[channel])
			}
		}
	}
	return input
}

const rgbChannels = 3

func roundUp(side int) int { return (side + yunetBlock - 1) / yunetBlock * yunetBlock }

// yunetGrid is what the network says about each cell of one stride.
type yunetGrid struct {
	stride, columns                   int
	class, object, boxes, landmarkers []float32
}

func gridOf(outputs map[string]onnxgraph.Tensor, stride int, input []int) (yunetGrid, error) {
	named := func(kind string) []float32 { return outputs[fmt.Sprintf("%s_%d", kind, stride)].Values }
	grid := yunetGrid{stride: stride, columns: input[3] / stride, class: named("cls"), object: named("obj"), boxes: named("bbox"), landmarkers: named("kps")}
	cells := grid.columns * (input[2] / stride)
	if len(grid.class) != cells || len(grid.object) != cells || len(grid.boxes) != cells*boxValues || len(grid.landmarkers) != cells*landmarkValues {
		return yunetGrid{}, fmt.Errorf("stride %d has %d scores, %d boxes and %d landmarks, expected %d cells", stride,
			len(grid.class), len(grid.boxes), len(grid.landmarkers), cells)
	}
	return grid, nil
}

func (g yunetGrid) detections() []Detection {
	var found []Detection
	for cell := range g.class {
		confidence := math.Sqrt(unit(g.class[cell]) * unit(g.object[cell]))
		if confidence >= minConfidence {
			found = append(found, g.detection(cell, confidence))
		}
	}
	return found
}

func unit(score float32) float64 { return float64(min(max(score, 0), 1)) }

// detection reads one cell: positions count from it, in strides, and sizes
// are logarithms.
func (g yunetGrid) detection(cell int, confidence float64) Detection {
	stride := float64(g.stride)
	at := func(x, y float32) Point {
		return Point{X: (float64(cell%g.columns) + float64(x)) * stride, Y: (float64(cell/g.columns) + float64(y)) * stride}
	}
	box := g.boxes[cell*boxValues:]
	center, width, height := at(box[0], box[1]), math.Exp(float64(box[2]))*stride, math.Exp(float64(box[3]))*stride
	found := Detection{Box: Box{X: center.X - width/2, Y: center.Y - height/2, Width: width, Height: height}, Confidence: confidence}
	for i := range found.Landmarks {
		mark := g.landmarkers[cell*landmarkValues+2*i:]
		found.Landmarks[i] = at(mark[0], mark[1])
	}
	return found
}

// enlarged is the detection in a picture x and y times as large.
func (d Detection) enlarged(x, y float64) Detection {
	d.Box = Box{X: d.Box.X * x, Y: d.Box.Y * y, Width: d.Box.Width * x, Height: d.Box.Height * y}
	for i, mark := range d.Landmarks {
		d.Landmarks[i] = Point{X: mark.X * x, Y: mark.Y * y}
	}
	return d
}

// withoutRepeats keeps the surest of the detections of each face.
func withoutRepeats(candidates []Detection) []Detection {
	slices.SortStableFunc(candidates, func(a, b Detection) int { return cmp.Compare(b.Confidence, a.Confidence) })
	var kept []Detection
	for _, candidate := range candidates {
		if !slices.ContainsFunc(kept, func(other Detection) bool { return candidate.Box.overlap(other.Box) > maxOverlap }) {
			kept = append(kept, candidate)
		}
	}
	return kept
}

func sortLeftToRight(found []Detection) {
	slices.SortStableFunc(found, func(a, b Detection) int { return cmp.Or(cmp.Compare(a.Box.X, b.Box.X), cmp.Compare(a.Box.Y, b.Box.Y)) })
}
