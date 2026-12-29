// Package onnxgraph reads the small convolutional networks cade finds faces
// with (#23) from their ONNX files and runs them on the CPU, in Go: llama.cpp
// does not read ONNX, and these networks need fifteen operators, too few to
// justify a second inference library.
package onnxgraph

import (
	"fmt"
	"slices"
)

// node is one step of a graph: an operator and the names of its values.
type node struct {
	operator   operatorName
	inputs     []string
	outputs    []string
	attributes attributes
}

// Graph is a network ready to run. It is not changed by Run, so several
// goroutines may share one.
type Graph struct {
	input   string
	outputs []string
	nodes   []node
	weights map[string]constant
}

// constant is a value stored in the file: weights, or the integers of a shape.
type constant struct {
	tensor   Tensor
	integers []int
}

// Outputs are the names Run returns.
func (g *Graph) Outputs() []string { return slices.Clone(g.outputs) }

// Run passes input through the network and returns its outputs by name.
//
//	outputs, err := graph.Run(picture)
//	scores := outputs["cls_8"].Values
func (g *Graph) Run(input Tensor) (map[string]Tensor, error) {
	computed := map[string]Tensor{g.input: input}
	for _, step := range g.nodes {
		result, err := g.runNode(step, computed)
		if err != nil {
			return nil, fmt.Errorf("run %s for %q: %w", step.operator, step.outputs[0], err)
		}
		computed[step.outputs[0]] = result
	}
	outputs := make(map[string]Tensor, len(g.outputs))
	for _, name := range g.outputs {
		output, found := computed[name]
		if !found {
			return nil, fmt.Errorf("output %q was never computed, expected a node to produce it", name)
		}
		outputs[name] = output
	}
	return outputs, nil
}

func (g *Graph) runNode(step node, computed map[string]Tensor) (Tensor, error) {
	arguments := make([]constant, len(step.inputs))
	for i, name := range step.inputs {
		if tensor, found := computed[name]; found {
			arguments[i] = constant{tensor: tensor}
			continue
		}
		stored, found := g.weights[name]
		if !found && name != "" {
			return Tensor{}, fmt.Errorf("input %q is neither computed nor stored", name)
		}
		arguments[i] = stored
	}
	return operators[step.operator].run(arguments, step.attributes)
}

// check refuses, when the file is read, what Run could not do.
func (g *Graph) check() error {
	for _, step := range g.nodes {
		known, found := operators[step.operator]
		if !found {
			return fmt.Errorf("operator %q, expected one of %v", step.operator, operatorNames())
		}
		if len(step.outputs) == 0 || len(step.inputs) < known.inputs {
			return fmt.Errorf("%s with %d inputs and %d outputs, expected at least %d and 1", step.operator, len(step.inputs), len(step.outputs), known.inputs)
		}
	}
	if g.input == "" || len(g.outputs) == 0 {
		return fmt.Errorf("graph with input %q and outputs %v, expected both", g.input, g.outputs)
	}
	return nil
}
