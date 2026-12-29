package onnxgraph

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/protoscan"
)

// message encodes fields as protoc does.
type message []byte

func (m message) tag(number uint64, wire protoscan.WireType) message {
	return binary.AppendUvarint(m, number<<3|uint64(wire))
}

func (m message) integer(number, value uint64) message {
	return binary.AppendUvarint(m.tag(number, protoscan.WireVarint), value)
}

func (m message) bytes(number uint64, value []byte) message {
	return append(binary.AppendUvarint(m.tag(number, protoscan.WireBytes), uint64(len(value))), value...)
}

func (m message) text(number uint64, value string) message { return m.bytes(number, []byte(value)) }

func (m message) float(number uint64, value float32) message {
	return binary.LittleEndian.AppendUint32(m.tag(number, protoscan.WireFixed32), math.Float32bits(value))
}

func rawFloats(values ...float32) []byte {
	var raw []byte
	for _, value := range values {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(value))
	}
	return raw
}

func named(name string) message { return message{}.text(valueName, name) }

// scaledFile multiplies its input by 3 and pads the shape: it stores weights
// raw and a shape packed, the two ways the real files do.
func scaledFile(operator string) []byte {
	three := message{}.integer(tensorDimensions, 1).integer(tensorType, elementFloat32).text(tensorName, "three").bytes(tensorRaw, rawFloats(3))
	shape := message{}.integer(tensorDimensions, 2).integer(tensorType, elementInt64).text(tensorName, "shape").
		bytes(tensorIntegers, binary.AppendUvarint([]byte{1}, math.MaxUint64))
	scale := message{}.text(nodeInput, "in").text(nodeInput, "three").text(nodeOutput, "scaled").text(nodeOperator, operator)
	reshape := message{}.text(nodeInput, "scaled").text(nodeInput, "shape").text(nodeOutput, "out").text(nodeOperator, "Reshape").
		bytes(nodeAttribute, message{}.text(attributeName, "epsilon").float(attributeFloat, 0.5)).
		bytes(nodeAttribute, message{}.text(attributeName, "pads").integer(attributeIntegers, 1).integer(attributeIntegers, 2))
	graph := message{}.bytes(graphNode, scale).bytes(graphNode, reshape).bytes(graphInitializer, three).bytes(graphInitializer, shape).
		bytes(graphInput, named("three")).bytes(graphInput, named("in")).bytes(graphOutput, named("out"))
	return message{}.bytes(modelGraph, graph)
}

func TestParseReadsWeightsNodesAndNames(t *testing.T) {
	graph, err := Parse(scaledFile("Mul"))
	if err != nil {
		t.Fatal(err)
	}
	if graph.input != "in" || strings.Join(graph.Outputs(), " ") != "out" {
		t.Fatalf("input %q, outputs %v; want the input that is not a weight", graph.input, graph.outputs)
	}
	options := graph.nodes[1].attributes
	if options[attributeEpsilon].number != 0.5 || len(options[attributePads].integers) != 2 {
		t.Fatalf("attributes = %+v, want the float and both integers", options)
	}
	outputs, err := graph.Run(picture(1, 1, 2, 1, 2))
	if err != nil {
		t.Fatal(err)
	}
	expect(t, outputs["out"], []int{1, 2}, 3, 6)
}

func TestParseRefusesOtherFiles(t *testing.T) {
	short := message{}.integer(tensorDimensions, 4).integer(tensorType, elementFloat32).text(tensorName, "w").bytes(tensorRaw, rawFloats(3))
	halves := message{}.integer(tensorDimensions, 1).integer(tensorType, 10).text(tensorName, "w").bytes(tensorRaw, []byte{0, 0})
	whole := scaledFile("Mul")
	cases := map[string][]byte{
		`operator "Softmax"`:  scaledFile("Softmax"),
		"0 graphs":            {},
		"has 1 values":        message{}.bytes(modelGraph, message{}.bytes(graphInitializer, short)),
		"element type 10":     message{}.bytes(modelGraph, message{}.bytes(graphInitializer, halves)),
		"expected both":       message{}.bytes(modelGraph, message{}.bytes(graphOutput, named("out"))),
		"protobuf field":      whole[:len(whole)-3],
		"with 1 inputs and 0": message{}.bytes(modelGraph, message{}.bytes(graphNode, message{}.text(nodeInput, "in").text(nodeOperator, "Mul"))),
	}
	for want, raw := range cases {
		if _, err := Parse(raw); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse error = %v, want one saying %q", err, want)
		}
	}
}
