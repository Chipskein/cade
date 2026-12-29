package testfakes

import (
	"bytes"
	"encoding/binary"
)

// Value-type tags of the GGUF format.
const (
	ggufUint32 uint32 = 4
	ggufString uint32 = 8
)

// FakeGGUF is a model file with metadata and no tensors.
//
//	model := new(testfakes.FakeGGUF).Text("general.architecture", "qwen35").Number("qwen35.embedding_length", 2560).String()
type FakeGGUF struct {
	count   uint64
	entries bytes.Buffer
}

// Text adds a string entry.
func (g *FakeGGUF) Text(key, value string) *FakeGGUF {
	g.key(key, ggufString)
	g.text(value)
	return g
}

// Number adds a uint32 entry.
func (g *FakeGGUF) Number(key string, value uint32) *FakeGGUF {
	g.key(key, ggufUint32)
	g.entries.Write(binary.LittleEndian.AppendUint32(nil, value))
	return g
}

// String is the file's content.
func (g *FakeGGUF) String() string {
	header := binary.LittleEndian.AppendUint32([]byte("GGUF"), 3)
	header = binary.LittleEndian.AppendUint64(header, 0) // tensors
	header = binary.LittleEndian.AppendUint64(header, g.count)
	return string(header) + g.entries.String()
}

func (g *FakeGGUF) key(key string, kind uint32) {
	g.count++
	g.text(key)
	g.entries.Write(binary.LittleEndian.AppendUint32(nil, kind))
}

func (g *FakeGGUF) text(value string) {
	g.entries.Write(binary.LittleEndian.AppendUint64(nil, uint64(len(value))))
	g.entries.WriteString(value)
}
