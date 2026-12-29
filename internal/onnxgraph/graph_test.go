package onnxgraph

import (
	"slices"
	"strings"
	"testing"
)

// runOne runs a graph of a single node over input.
func runOne(t *testing.T, operator operatorName, input Tensor, weights map[string]constant, options attributes) Tensor {
	t.Helper()
	step := node{operator: operator, inputs: []string{"in"}, outputs: []string{"out"}, attributes: options}
	for i := range len(weights) {
		step.inputs = append(step.inputs, weightNames[i])
	}
	graph := &Graph{input: "in", outputs: []string{"out"}, nodes: []node{step}, weights: weights}
	outputs, err := graph.Run(input)
	if err != nil {
		t.Fatal(err)
	}
	return outputs["out"]
}

// weightNames order a node's stored inputs.
var weightNames = []string{"w0", "w1", "w2", "w3"}

func stored(tensors ...Tensor) map[string]constant {
	weights := map[string]constant{}
	for i, tensor := range tensors {
		weights[weightNames[i]] = constant{tensor: tensor}
	}
	return weights
}

func picture(channels, height, width int, values ...float32) Tensor {
	return Tensor{Shape: []int{1, channels, height, width}, Values: values}
}

func row(values ...float32) Tensor { return Tensor{Shape: []int{len(values)}, Values: values} }

func integers(values ...int) attributeValue { return attributeValue{integers: values} }

func expect(t *testing.T, got Tensor, shape []int, values ...float32) {
	t.Helper()
	if !slices.Equal(got.Shape, shape) || !slices.Equal(got.Values, values) {
		t.Fatalf("got %v %v, want %v %v", got.Shape, got.Values, shape, values)
	}
}

func TestConvolutionPadsAndStrides(t *testing.T) {
	input := picture(1, 3, 3, 1, 2, 3, 4, 5, 6, 7, 8, 9)
	ones := Tensor{Shape: []int{1, 1, 3, 3}, Values: []float32{1, 1, 1, 1, 1, 1, 1, 1, 1}}
	padded := attributes{attributePads: integers(1, 1, 1, 1), attributeStrides: integers(2, 2)}
	expect(t, runOne(t, opConv, input, stored(ones, row(100)), padded), []int{1, 1, 2, 2}, 112, 116, 124, 128)
	expect(t, runOne(t, opConv, input, stored(ones), attributes{}), []int{1, 1, 1, 1}, 45)
}

func TestDepthwiseConvolutionKeepsChannelsApart(t *testing.T) {
	input := picture(2, 1, 2, 1, 2, 10, 20)
	kernels := Tensor{Shape: []int{2, 1, 1, 2}, Values: []float32{1, 1, 1, -1}}
	expect(t, runOne(t, opConv, input, stored(kernels), attributes{attributeGroup: integers(2)}), []int{1, 2, 1, 1}, 3, -10)
}

func TestPointwiseConvolutionMixesEveryChannel(t *testing.T) {
	input := picture(5, 1, 2, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10)
	mix := Tensor{Shape: []int{2, 5, 1, 1}, Values: []float32{1, 1, 1, 1, 1, 0, 0, 0, 0, 2}}
	expect(t, runOne(t, opConv, input, stored(mix), attributes{}), []int{1, 2, 1, 2}, 25, 30, 18, 20)
}

func TestMaxPoolAndResize(t *testing.T) {
	input := picture(1, 2, 4, -1, -2, 3, 4, -5, -6, 7, 1)
	halved := runOne(t, opMaxPool, input, nil, attributes{attributeKernel: integers(2, 2), attributeStrides: integers(2, 2)})
	expect(t, halved, []int{1, 1, 1, 2}, -1, 7)
	doubled := runOne(t, opResize, halved, stored(row(), row(1, 1, 2, 2)), attributes{attributeMode: {text: resizeModeNearest}})
	expect(t, doubled, []int{1, 1, 2, 4}, -1, -1, 7, 7, -1, -1, 7, 7)
}

func TestActivationsAndArithmetic(t *testing.T) {
	input := picture(2, 1, 2, -2, 2, -4, 4)
	expect(t, runOne(t, opRelu, input, nil, nil), input.Shape, 0, 2, 0, 4)
	expect(t, runOne(t, opPRelu, input, stored(row(0.5, 0.25)), nil), input.Shape, -1, 2, -1, 4)
	expect(t, runOne(t, opSub, input, stored(row(1)), nil), input.Shape, -3, 1, -5, 3)
	expect(t, runOne(t, opAdd, input, stored(input), nil), input.Shape, -4, 4, -8, 8)
	expect(t, runOne(t, opMul, input, stored(row(2)), nil), input.Shape, -4, 4, -8, 8)
	expect(t, runOne(t, opSigmoid, picture(1, 1, 1, 0), nil, nil), []int{1, 1, 1, 1}, 0.5)
	expect(t, runOne(t, opDropout, input, nil, nil), input.Shape, input.Values...)
}

func TestNormalizeAndFullyConnected(t *testing.T) {
	input := picture(2, 1, 1, 3, 10)
	exact := attributes{attributeEpsilon: {number: 0}}
	expect(t, runOne(t, opBatchNorm, input, stored(row(2, 1), row(1, 0), row(1, 4), row(4, 9)), exact), input.Shape, 3, 2)
	weights := Tensor{Shape: []int{2, 2}, Values: []float32{1, 1, 0, 2}}
	expect(t, runOne(t, opGemm, input, stored(weights, row(1, -1)), attributes{attributeTransposeB: integers(1)}), []int{1, 2}, 14, 19)
}

func TestTransposeReshapeAndFlatten(t *testing.T) {
	input := picture(2, 1, 3, 1, 2, 3, 4, 5, 6)
	moved := runOne(t, opTranspose, input, nil, attributes{attributePermuted: integers(0, 2, 3, 1)})
	expect(t, moved, []int{1, 1, 3, 2}, 1, 4, 2, 5, 3, 6)
	shaped := runOne(t, opReshape, moved, map[string]constant{"w0": {integers: []int{1, -1, 2}}}, nil)
	expect(t, shaped, []int{1, 3, 2}, 1, 4, 2, 5, 3, 6)
	expect(t, runOne(t, opFlatten, input, nil, nil), []int{1, 6}, input.Values...)
}

func TestRunRefusesWhatDoesNotFit(t *testing.T) {
	kernel := Tensor{Shape: []int{1, 1, 3, 3}, Values: make([]float32, 9)}
	cases := map[string]struct {
		operator operatorName
		input    Tensor
		weights  map[string]constant
		options  attributes
	}{
		"kernel larger than the picture": {opConv, picture(1, 1, 1, 1), stored(kernel), nil},
		"dilated kernel":                 {opConv, picture(1, 3, 3, make([]float32, 9)...), stored(kernel), attributes{attributeDilations: integers(2, 2)}},
		"weights for other channels":     {opConv, picture(2, 1, 1, 1, 1), stored(kernel), nil},
		"shapes that differ":             {opAdd, picture(1, 1, 3, 1, 2, 3), stored(row(1, 2)), nil},
		"fractional resize":              {opResize, picture(1, 1, 1, 1), stored(row(), row(1, 1, 1.5, 2)), attributes{attributeMode: {text: resizeModeNearest}}},
		"reshape to another size":        {opReshape, picture(1, 1, 3, 1, 2, 3), map[string]constant{"w0": {integers: []int{1, 2}}}, nil},
	}
	for name, test := range cases {
		step := node{operator: test.operator, inputs: []string{"in", "w0", "w1"}[:1+len(test.weights)], outputs: []string{"out"}, attributes: test.options}
		graph := &Graph{input: "in", outputs: []string{"out"}, nodes: []node{step}, weights: test.weights}
		if _, err := graph.Run(test.input); err == nil || !strings.Contains(err.Error(), string(test.operator)) {
			t.Errorf("%s: error %v, want one naming %s", name, err, test.operator)
		}
	}
}
