package onnxgraph

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
)

// window is how a kernel moves over a picture.
type window struct {
	kernelHeight, kernelWidth int
	strideY, strideX          int
	top, left                 int
	outHeight, outWidth       int
}

// autoPadNone are the spellings of "use the pads attribute".
var autoPadNone = []string{"", "NOTSET"}

// windowOver works out where a kernel of height × width lands on input.
func windowOver(input planes, height, width int, options attributes) (window, error) {
	strides, pads := []int{1, 1}, []int{0, 0, 0, 0}
	if stated := options[attributeStrides].integers; len(stated) == len(strides) {
		strides = stated
	}
	if stated := options[attributePads].integers; len(stated) == len(pads) {
		pads = stated
	}
	dilated := slices.ContainsFunc(options[attributeDilations].integers, func(step int) bool { return step != 1 })
	if autoPad := options[attributeAutoPad].text; dilated || options.integer(attributeCeilMode, 0) != 0 || !slices.Contains(autoPadNone, autoPad) {
		return window{}, fmt.Errorf("dilated=%v, ceil_mode=%d, auto_pad=%q, expected none of them", dilated, options.integer(attributeCeilMode, 0), autoPad)
	}
	moved := window{kernelHeight: height, kernelWidth: width, strideY: strides[0], strideX: strides[1], top: pads[0], left: pads[1]}
	freeY, freeX := input.height+pads[0]+pads[2]-height, input.width+pads[1]+pads[3]-width
	if min(height, width, moved.strideY, moved.strideX) < 1 || min(freeY, freeX) < 0 {
		return window{}, fmt.Errorf("%d×%d kernel, strides %v over a %d×%d picture, expected it to fit", height, width, strides, input.height, input.width)
	}
	moved.outHeight, moved.outWidth = freeY/moved.strideY+1, freeX/moved.strideX+1
	return moved, nil
}

// columns are the output columns whose kernel cell x falls inside a picture
// width wide.
func (w window) columns(x, width int) (first, end int) {
	first = max(0, ceilDivide(w.left-x, w.strideX))
	return first, min(w.outWidth, ceilDivide(width+w.left-x, w.strideX))
}

func ceilDivide(value, by int) int {
	if value <= 0 {
		return 0
	}
	return (value + by - 1) / by
}

// convolution is one Conv node being computed.
type convolution struct {
	window
	input   Tensor
	from    planes
	weights []float32
	// perGroup is how many input channels each output channel reads: 1 when
	// depthwise, all of them when not grouped.
	perGroup, outPerGroup int
}

func convolve(inputs []constant, options attributes) (Tensor, error) {
	input, weights := inputs[0].tensor, inputs[1].tensor
	from, err := input.planes()
	if err != nil {
		return Tensor{}, err
	}
	group := options.integer(attributeGroup, 1)
	if len(weights.Shape) != pictureRank || group < 1 || weights.Shape[1]*group != from.channels || weights.Shape[0]%group != 0 {
		return Tensor{}, fmt.Errorf("weights %v in %d groups over %d channels, expected them to match", weights.Shape, group, from.channels)
	}
	moved, err := windowOver(from, weights.Shape[2], weights.Shape[3], options)
	if err != nil {
		return Tensor{}, err
	}
	work := convolution{window: moved, input: input, from: from, weights: weights.Values, perGroup: weights.Shape[1], outPerGroup: weights.Shape[0] / group}
	output := NewTensor(1, weights.Shape[0], moved.outHeight, moved.outWidth)
	area := moved.outHeight * moved.outWidth
	inParallel(weights.Shape[0], func(channel int) {
		plane := output.Values[channel*area : (channel+1)*area]
		if len(inputs) > 2 && len(inputs[2].tensor.Values) > channel {
			fill(plane, inputs[2].tensor.Values[channel])
		}
		work.addTo(plane, channel)
	})
	return output, nil
}

func fill(values []float32, value float32) {
	for i := range values {
		values[i] = value
	}
}

// inParallel runs work for each channel on every core; channels do not share
// memory they write.
func inParallel(channels int, work func(channel int)) {
	workers := min(runtime.GOMAXPROCS(0), channels)
	var running sync.WaitGroup
	for worker := range workers {
		running.Go(func() {
			for channel := worker; channel < channels; channel += workers {
				work(channel)
			}
		})
	}
	running.Wait()
}

// isPointwise says the kernel only mixes channels: most of the work of both
// networks, done over whole planes.
func (c convolution) isPointwise() bool {
	return c.kernelHeight == 1 && c.kernelWidth == 1 && c.strideX == 1 && c.strideY == 1 && c.outHeight == c.from.height && c.outWidth == c.from.width
}

// addTo adds to plane what output channel sees.
func (c convolution) addTo(plane []float32, channel int) {
	cells := c.kernelHeight * c.kernelWidth
	kernels := c.weights[channel*c.perGroup*cells : (channel+1)*c.perGroup*cells]
	first := channel / c.outPerGroup * c.perGroup
	if c.isPointwise() {
		c.mixPlanes(plane, kernels, first)
		return
	}
	for i := range c.perGroup {
		c.slide(plane, kernels[i*cells:(i+1)*cells], c.plane(first+i))
	}
}

func (c convolution) plane(channel int) []float32 {
	area := c.from.area()
	return c.input.Values[channel*area : (channel+1)*area]
}

// mixedAtOnce is how many planes mixPlanes adds per pass over the output;
// one at a time spends the time loading and storing the output.
const mixedAtOnce = 4

func (c convolution) mixPlanes(plane, kernels []float32, first int) {
	mixed := 0
	for ; mixed+mixedAtOnce <= len(kernels); mixed += mixedAtOnce {
		at := first + mixed
		addFour(plane, [mixedAtOnce]float32(kernels[mixed:]), c.plane(at), c.plane(at+1), c.plane(at+2), c.plane(at+3))
	}
	for ; mixed < len(kernels); mixed++ {
		addScaled(plane, kernels[mixed], c.plane(first+mixed))
	}
}

func addFour(sum []float32, by [mixedAtOnce]float32, a, b, c, d []float32) {
	a, b, c, d = a[:len(sum)], b[:len(sum)], c[:len(sum)], d[:len(sum)]
	for i := range sum {
		sum[i] += by[0]*a[i] + by[1]*b[i] + by[2]*c[i] + by[3]*d[i]
	}
}

func addScaled(sum []float32, by float32, values []float32) {
	values = values[:len(sum)]
	for i := range sum {
		sum[i] += by * values[i]
	}
}

// slide adds one kernel moved over one input plane.
func (c convolution) slide(plane, kernel, source []float32) {
	for row := range c.outHeight {
		out := plane[row*c.outWidth : (row+1)*c.outWidth]
		for y := range c.kernelHeight {
			from := row*c.strideY + y - c.top
			if from < 0 || from >= c.from.height {
				continue
			}
			c.slideRow(out, kernel[y*c.kernelWidth:(y+1)*c.kernelWidth], source[from*c.from.width:(from+1)*c.from.width])
		}
	}
}

func (c convolution) slideRow(out, kernel, source []float32) {
	for x, weight := range kernel {
		first, end := c.columns(x, len(source))
		if c.strideX == 1 && first < end {
			addScaled(out[first:end], weight, source[first+x-c.left:])
			continue
		}
		for column := first; column < end; column++ {
			out[column] += weight * source[column*c.strideX+x-c.left]
		}
	}
}

func maxPool(inputs []constant, options attributes) (Tensor, error) {
	input := inputs[0].tensor
	from, err := input.planes()
	kernel := options[attributeKernel].integers
	if err != nil || len(kernel) != 2 {
		return Tensor{}, fmt.Errorf("kernel %v over shape %v, expected two sides over a picture", kernel, input.Shape)
	}
	moved, err := windowOver(from, kernel[0], kernel[1], options)
	if err != nil {
		return Tensor{}, err
	}
	output := NewTensor(1, from.channels, moved.outHeight, moved.outWidth)
	area := moved.outHeight * moved.outWidth
	inParallel(from.channels, func(channel int) {
		source := input.Values[channel*from.area() : (channel+1)*from.area()]
		for i := range area {
			output.Values[channel*area+i] = moved.largest(source, from, i/moved.outWidth, i%moved.outWidth)
		}
	})
	return output, nil
}

// largest is the maximum under the kernel at an output position.
func (w window) largest(source []float32, from planes, row, column int) float32 {
	top, left := row*w.strideY-w.top, column*w.strideX-w.left
	best := source[max(top, 0)*from.width+max(left, 0)]
	for y := max(top, 0); y < min(top+w.kernelHeight, from.height); y++ {
		for x := max(left, 0); x < min(left+w.kernelWidth, from.width); x++ {
			best = max(best, source[y*from.width+x])
		}
	}
	return best
}

// resizeModeNearest is the only Resize mode the networks use.
const resizeModeNearest = "nearest"

// resizeNearest enlarges a picture by whole factors, repeating pixels.
func resizeNearest(inputs []constant, options attributes) (Tensor, error) {
	input, scales := inputs[0].tensor, inputs[2].tensor.Values
	from, err := input.planes()
	if err != nil {
		return Tensor{}, err
	}
	if mode := options[attributeMode].text; len(scales) != pictureRank || mode != resizeModeNearest || !isWhole(scales) {
		return Tensor{}, fmt.Errorf("mode %q with scales %v, expected nearest with four whole factors", mode, scales)
	}
	factorY, factorX := int(scales[2]), int(scales[3])
	output := NewTensor(1, from.channels, from.height*factorY, from.width*factorX)
	width := from.width * factorX
	for i := range output.Values {
		channel, row := i/(width*from.height*factorY), i/width%(from.height*factorY)
		output.Values[i] = input.Values[channel*from.area()+row/factorY*from.width+i%width/factorX]
	}
	return output, nil
}

func isWhole(scales []float32) bool {
	return !slices.ContainsFunc(scales, func(scale float32) bool { return scale < 1 || scale != float32(int(scale)) })
}
