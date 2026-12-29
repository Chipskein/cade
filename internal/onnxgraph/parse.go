package onnxgraph

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/chipskein/cade/internal/protoscan"
)

// Field numbers of onnx.proto, only those read here.
const (
	modelGraph = 7

	graphNode        = 1
	graphInitializer = 5
	graphInput       = 11
	graphOutput      = 12
	valueName        = 1

	nodeInput     = 1
	nodeOutput    = 2
	nodeOperator  = 4
	nodeAttribute = 5

	attributeName     = 1
	attributeFloat    = 2
	attributeInteger  = 3
	attributeText     = 4
	attributeIntegers = 8

	tensorDimensions = 1
	tensorType       = 2
	tensorFloats     = 4
	tensorIntegers   = 7
	tensorName       = 8
	tensorRaw        = 9
)

// Element types of a stored tensor (TensorProto.DataType).
const (
	elementFloat32 = 1
	elementInt64   = 7
)

const (
	float32Bytes = 4
	int64Bytes   = 8
)

// Parse reads an ONNX file, refusing one with an operator cade cannot run.
//
//	graph, err := onnxgraph.Parse(raw)
func Parse(raw []byte) (*Graph, error) {
	model, err := protoscan.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("read %d-byte ONNX file: %w", len(raw), err)
	}
	bodies := protoscan.Bytes(model, modelGraph)
	if len(bodies) != 1 {
		return nil, fmt.Errorf("read %d-byte ONNX file: %d graphs, expected 1", len(raw), len(bodies))
	}
	fields, err := protoscan.Parse(bodies[0])
	if err != nil {
		return nil, fmt.Errorf("read ONNX graph: %w", err)
	}
	graph, err := parseGraph(fields)
	if err != nil {
		return nil, fmt.Errorf("read ONNX graph: %w", err)
	}
	return graph, graph.check()
}

func parseGraph(fields []protoscan.Field) (*Graph, error) {
	graph := &Graph{weights: map[string]constant{}}
	for _, raw := range protoscan.Bytes(fields, graphInitializer) {
		name, stored, err := parseConstant(raw)
		if err != nil {
			return nil, err
		}
		graph.weights[name] = stored
	}
	for _, raw := range protoscan.Bytes(fields, graphNode) {
		step, err := parseNode(raw)
		if err != nil {
			return nil, err
		}
		graph.nodes = append(graph.nodes, step)
	}
	return graph, graph.nameValues(fields)
}

// nameValues finds the network's input and outputs; older files also list
// every weight as an input.
func (g *Graph) nameValues(fields []protoscan.Field) error {
	inputs, err := valueNames(protoscan.Bytes(fields, graphInput))
	if err != nil {
		return err
	}
	for _, name := range inputs {
		if _, stored := g.weights[name]; !stored {
			g.input = name
		}
	}
	g.outputs, err = valueNames(protoscan.Bytes(fields, graphOutput))
	return err
}

func valueNames(values [][]byte) ([]string, error) {
	var names []string
	for _, raw := range values {
		fields, err := protoscan.Parse(raw)
		if err != nil {
			return nil, err
		}
		names = append(names, protoscan.String(fields, valueName))
	}
	return names, nil
}

func parseNode(raw []byte) (node, error) {
	fields, err := protoscan.Parse(raw)
	if err != nil {
		return node{}, err
	}
	step := node{operator: operatorName(protoscan.String(fields, nodeOperator)), inputs: texts(fields, nodeInput), outputs: texts(fields, nodeOutput),
		attributes: attributes{}}
	for _, encoded := range protoscan.Bytes(fields, nodeAttribute) {
		attribute, err := protoscan.Parse(encoded)
		if err != nil {
			return node{}, fmt.Errorf("attribute of %s: %w", step.operator, err)
		}
		step.attributes[attributeKey(protoscan.String(attribute, attributeName))] = parseAttribute(attribute)
	}
	return step, nil
}

func texts(fields []protoscan.Field, number uint64) []string {
	var found []string
	for _, raw := range protoscan.Bytes(fields, number) {
		found = append(found, string(raw))
	}
	return found
}

func parseAttribute(fields []protoscan.Field) attributeValue {
	value := attributeValue{text: protoscan.String(fields, attributeText), integers: integersOf(fields, attributeIntegers)}
	if single := integersOf(fields, attributeInteger); len(single) > 0 {
		value.integers = single
	}
	for _, field := range fields {
		if field.Number == attributeFloat && field.Type == protoscan.WireFixed32 {
			value.number = math.Float32frombits(binary.LittleEndian.Uint32(field.Bytes))
		}
	}
	return value
}

// integersOf reads a repeated integer field, written one by one or packed.
func integersOf(fields []protoscan.Field, number uint64) []int {
	var values []int
	for _, field := range fields {
		switch {
		case field.Number != number:
		case field.Type == protoscan.WireVarint:
			values = append(values, int(int64(field.Varint)))
		case field.Type == protoscan.WireBytes:
			values = append(values, unpackedVarints(field.Bytes)...)
		}
	}
	return values
}

func unpackedVarints(raw []byte) []int {
	var values []int
	for len(raw) > 0 {
		value, size := binary.Uvarint(raw)
		if size <= 0 {
			return values
		}
		values, raw = append(values, int(int64(value))), raw[size:]
	}
	return values
}

func parseConstant(raw []byte) (string, constant, error) {
	fields, err := protoscan.Parse(raw)
	if err != nil {
		return "", constant{}, fmt.Errorf("stored tensor: %w", err)
	}
	name, shape := protoscan.String(fields, tensorName), integersOf(fields, tensorDimensions)
	stored, err := constantOf(fields)
	if err != nil {
		return "", constant{}, fmt.Errorf("stored tensor %q: %w", name, err)
	}
	stored.tensor.Shape = shape
	if count := len(stored.tensor.Values) + len(stored.integers); count != elementCount(shape) {
		return "", constant{}, fmt.Errorf("stored tensor %q of shape %v has %d values, expected %d", name, shape, count, elementCount(shape))
	}
	return name, stored, nil
}

func constantOf(fields []protoscan.Field) (constant, error) {
	elementType := 0
	if types := integersOf(fields, tensorType); len(types) > 0 {
		elementType = types[0]
	}
	raw := protoscan.Bytes(fields, tensorRaw)
	switch {
	case elementType == elementFloat32 && len(raw) > 0:
		return constant{tensor: Tensor{Values: float32s(raw[0])}}, nil
	case elementType == elementFloat32:
		return constant{tensor: Tensor{Values: floatsOf(fields, tensorFloats)}}, nil
	case elementType == elementInt64 && len(raw) > 0:
		return constant{integers: int64s(raw[0])}, nil
	case elementType == elementInt64:
		return constant{integers: integersOf(fields, tensorIntegers)}, nil
	}
	return constant{}, fmt.Errorf("element type %d, expected %d (float32) or %d (int64)", elementType, elementFloat32, elementInt64)
}

// floatsOf reads a repeated float field, one by one or packed: both are the
// same bytes once their tags are off.
func floatsOf(fields []protoscan.Field, number uint64) []float32 {
	var values []float32
	for _, field := range fields {
		if field.Number == number {
			values = append(values, float32s(field.Bytes)...)
		}
	}
	return values
}

func float32s(raw []byte) []float32 {
	values := make([]float32, len(raw)/float32Bytes)
	for i := range values {
		values[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*float32Bytes:]))
	}
	return values
}

func int64s(raw []byte) []int {
	values := make([]int, len(raw)/int64Bytes)
	for i := range values {
		values[i] = int(int64(binary.LittleEndian.Uint64(raw[i*int64Bytes:])))
	}
	return values
}
