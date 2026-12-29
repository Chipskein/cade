package onnxgraph

import (
	"fmt"
	"maps"
	"math"
	"slices"
)

// operatorName is an ONNX operator, as files write it.
type operatorName string

const (
	opAdd       operatorName = "Add"
	opSub       operatorName = "Sub"
	opMul       operatorName = "Mul"
	opConv      operatorName = "Conv"
	opRelu      operatorName = "Relu"
	opPRelu     operatorName = "PRelu"
	opSigmoid   operatorName = "Sigmoid"
	opMaxPool   operatorName = "MaxPool"
	opResize    operatorName = "Resize"
	opBatchNorm operatorName = "BatchNormalization"
	opTranspose operatorName = "Transpose"
	opReshape   operatorName = "Reshape"
	opFlatten   operatorName = "Flatten"
	opDropout   operatorName = "Dropout"
	opGemm      operatorName = "Gemm"
)

// operator computes a node's first output; inputs is how many it needs.
type operator struct {
	inputs int
	run    func(inputs []constant, options attributes) (Tensor, error)
}

var operators = map[operatorName]operator{
	opAdd:       {2, elementwise(func(a, b float32) float32 { return a + b })},
	opSub:       {2, elementwise(func(a, b float32) float32 { return a - b })},
	opMul:       {2, elementwise(func(a, b float32) float32 { return a * b })},
	opConv:      {2, convolve},
	opRelu:      {1, activation(func(x float32) float32 { return max(x, 0) })},
	opSigmoid:   {1, activation(func(x float32) float32 { return float32(1 / (1 + math.Exp(-float64(x)))) })},
	opPRelu:     {2, parametricRelu},
	opMaxPool:   {1, maxPool},
	opResize:    {3, resizeNearest},
	opBatchNorm: {5, batchNormalize},
	opTranspose: {1, transpose},
	opReshape:   {2, func(in []constant, _ attributes) (Tensor, error) { return in[0].tensor.reshaped(in[1].integers) }},
	opFlatten:   {1, func(in []constant, _ attributes) (Tensor, error) { return in[0].tensor.reshaped([]int{1, -1}) }},
	// Dropout only acts while training.
	opDropout: {1, func(in []constant, _ attributes) (Tensor, error) { return in[0].tensor, nil }},
	opGemm:    {2, fullyConnected},
}

func operatorNames() []operatorName { return slices.Sorted(maps.Keys(operators)) }

// attributeKey names an operator's option.
type attributeKey string

const (
	attributeKernel     attributeKey = "kernel_shape"
	attributeStrides    attributeKey = "strides"
	attributePads       attributeKey = "pads"
	attributeDilations  attributeKey = "dilations"
	attributeGroup      attributeKey = "group"
	attributeCeilMode   attributeKey = "ceil_mode"
	attributeAutoPad    attributeKey = "auto_pad"
	attributePermuted   attributeKey = "perm"
	attributeEpsilon    attributeKey = "epsilon"
	attributeTransposeB attributeKey = "transB"
	attributeMode       attributeKey = "mode"
)

type attributeValue struct {
	integers []int
	number   float32
	text     string
}

type attributes map[attributeKey]attributeValue

// integer is the option key, or fallback when the file leaves it out.
func (a attributes) integer(key attributeKey, fallback int) int {
	if value, set := a[key]; set && len(value.integers) == 1 {
		return value.integers[0]
	}
	return fallback
}

func activation(apply func(float32) float32) func([]constant, attributes) (Tensor, error) {
	return func(inputs []constant, _ attributes) (Tensor, error) {
		input := inputs[0].tensor
		output := NewTensor(input.Shape...)
		for i, value := range input.Values {
			output.Values[i] = apply(value)
		}
		return output, nil
	}
}

// elementwise combines two tensors of one shape, or a tensor and a number.
func elementwise(combine func(a, b float32) float32) func([]constant, attributes) (Tensor, error) {
	return func(inputs []constant, _ attributes) (Tensor, error) {
		left, right := inputs[0].tensor, inputs[1].tensor
		if len(right.Values) != len(left.Values) && len(right.Values) != 1 {
			return Tensor{}, fmt.Errorf("shapes %v and %v, expected the same or a single number", left.Shape, right.Shape)
		}
		step := 1
		if len(right.Values) == 1 {
			step = 0
		}
		output := NewTensor(left.Shape...)
		for i, value := range left.Values {
			output.Values[i] = combine(value, right.Values[i*step])
		}
		return output, nil
	}
}

func parametricRelu(inputs []constant, _ attributes) (Tensor, error) {
	input, slopes := inputs[0].tensor, inputs[1].tensor.Values
	channels, span, err := input.channelSpan()
	if err != nil || len(slopes) != channels {
		return Tensor{}, fmt.Errorf("%d slopes for shape %v, expected one per channel (%v)", len(slopes), input.Shape, err)
	}
	output := NewTensor(input.Shape...)
	for i, value := range input.Values {
		if value < 0 {
			value *= slopes[i/span]
		}
		output.Values[i] = value
	}
	return output, nil
}

// batchNormEpsilon is ONNX's default.
const batchNormEpsilon = 1e-5

// batchNormalize applies the mean and variance learned in training.
func batchNormalize(inputs []constant, options attributes) (Tensor, error) {
	input, scale, bias := inputs[0].tensor, inputs[1].tensor.Values, inputs[2].tensor.Values
	mean, variance := inputs[3].tensor.Values, inputs[4].tensor.Values
	channels, span, err := input.channelSpan()
	if err != nil {
		return Tensor{}, err
	}
	if min(len(scale), len(bias), len(mean), len(variance)) != channels {
		return Tensor{}, fmt.Errorf("%d scales for shape %v, expected one per channel", len(scale), input.Shape)
	}
	epsilon := float32(batchNormEpsilon)
	if stated, set := options[attributeEpsilon]; set {
		epsilon = stated.number
	}
	output := NewTensor(input.Shape...)
	for channel := range channels {
		gain := scale[channel] / float32(math.Sqrt(float64(variance[channel]+epsilon)))
		offset := bias[channel] - mean[channel]*gain
		for i := channel * span; i < (channel+1)*span; i++ {
			output.Values[i] = input.Values[i]*gain + offset
		}
	}
	return output, nil
}

func transpose(inputs []constant, options attributes) (Tensor, error) {
	input, order := inputs[0].tensor, options[attributePermuted].integers
	if len(order) != len(input.Shape) {
		return Tensor{}, fmt.Errorf("order %v for shape %v, expected one entry per dimension", order, input.Shape)
	}
	shape, steps := make([]int, len(order)), make([]int, len(order))
	for i, from := range order {
		shape[i], steps[i] = input.Shape[from], elementCount(input.Shape[from+1:])
	}
	output := NewTensor(shape...)
	position := make([]int, len(shape))
	for i := range output.Values {
		source := 0
		for axis, at := range position {
			source += at * steps[axis]
		}
		output.Values[i] = input.Values[source]
		advance(position, shape)
	}
	return output, nil
}

// advance moves position to the next element in row-major order.
func advance(position, shape []int) {
	for axis := len(shape) - 1; axis >= 0; axis-- {
		position[axis]++
		if position[axis] < shape[axis] {
			return
		}
		position[axis] = 0
	}
}

// fullyConnected is Gemm as networks end with it: weights × input + bias.
func fullyConnected(inputs []constant, options attributes) (Tensor, error) {
	input, weights := inputs[0].tensor, inputs[1].tensor
	if options.integer(attributeTransposeB, 0) != 1 || len(weights.Shape) != 2 || weights.Shape[1] != len(input.Values) {
		return Tensor{}, fmt.Errorf("weights %v for %d values, expected outputs × values with transB=1", weights.Shape, len(input.Values))
	}
	output := NewTensor(1, weights.Shape[0])
	for row := range output.Values {
		start := row * len(input.Values)
		output.Values[row] = dot(weights.Values[start:start+len(input.Values)], input.Values)
	}
	if len(inputs) > 2 && len(inputs[2].tensor.Values) == len(output.Values) {
		for i, bias := range inputs[2].tensor.Values {
			output.Values[i] += bias
		}
	}
	return output, nil
}

func dot(a, b []float32) float32 {
	b = b[:len(a)]
	var sum float32
	for i, value := range a {
		sum += value * b[i]
	}
	return sum
}
