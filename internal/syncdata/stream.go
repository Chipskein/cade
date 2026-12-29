package syncdata

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"

	"github.com/chipskein/cade/internal/event"
)

// maxMessageBytes bounds one message, so a corrupt or hostile stream cannot
// fill the memory. The longest text cade keeps is far below it.
const maxMessageBytes = 256 << 20

// ErrTooLong means a message above maxMessageBytes.
var ErrTooLong = errors.New("sync message too long")

// Writer writes messages. Flush sends what is still held for compression, and
// is needed before waiting for an answer.
type Writer struct {
	compressed *zstd.Encoder
}

// NewWriter writes messages to out until Close.
func NewWriter(out io.Writer) (*Writer, error) {
	compressed, err := zstd.NewWriter(out, zstd.WithEncoderConcurrency(1))
	if err != nil {
		return nil, fmt.Errorf("start compressing the sync messages: %w", err)
	}
	return &Writer{compressed: compressed}, nil
}

func (w *Writer) Write(message Message) error {
	line, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("encode a %q message: %w", message.Kind, err)
	}
	if len(line) > maxMessageBytes {
		return fmt.Errorf("%w: %d bytes in a %q message, at most %d fit", ErrTooLong, len(line), message.Kind, maxMessageBytes)
	}
	if _, err := w.compressed.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("send a %q message: %w", message.Kind, err)
	}
	return nil
}

// Flush sends everything written so far.
func (w *Writer) Flush() error {
	if err := w.compressed.Flush(); err != nil {
		return fmt.Errorf("send the sync messages: %w", err)
	}
	return nil
}

// Close ends the stream, without closing what it writes to.
func (w *Writer) Close() error {
	if err := w.compressed.Close(); err != nil {
		return fmt.Errorf("finish sending the sync messages: %w", err)
	}
	return nil
}

// Reader reads the messages a Writer wrote.
type Reader struct {
	compressed *zstd.Decoder
	lines      *bufio.Reader
}

// NewReader reads messages from in. One goroutine only: a message is returned
// as soon as it arrives, which a conversation needs.
func NewReader(in io.Reader) (*Reader, error) {
	compressed, err := zstd.NewReader(in, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(maxMessageBytes))
	if err != nil {
		return nil, fmt.Errorf("start reading the sync messages: %w", err)
	}
	return &Reader{compressed: compressed, lines: bufio.NewReader(compressed)}, nil
}

// Close releases the decoder, without closing what it reads.
func (r *Reader) Close() { r.compressed.Close() }

// Read returns the next message, or io.EOF after the last one.
func (r *Reader) Read() (Message, error) {
	line, err := r.readLine()
	if err != nil {
		return Message{}, err
	}
	var message Message
	if err := json.Unmarshal(line, &message); err != nil {
		return Message{}, fmt.Errorf("read a sync message of %d bytes, expected one JSON object: %w", len(line), err)
	}
	return message, message.check()
}

func (r *Reader) readLine() ([]byte, error) {
	var line []byte
	for {
		part, err := r.lines.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > maxMessageBytes+1 {
			return nil, fmt.Errorf("%w: over %d bytes", ErrTooLong, maxMessageBytes)
		}
		switch {
		case err == nil:
			return line, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF) && len(line) == 0:
			return nil, io.EOF
		case errors.Is(err, io.EOF):
			return nil, fmt.Errorf("the sync messages end in the middle of one: %w", io.ErrUnexpectedEOF)
		}
		return nil, fmt.Errorf("receive the sync messages: %w", err)
	}
}

// errIncomplete means a message without the field its kind needs, which the
// rest of the code can then rely on.
var errIncomplete = errors.New("incomplete sync message")

func (m Message) check() error {
	complete := true
	switch m.Kind {
	case KindHello:
		complete = m.Hello != nil
	case KindEvent:
		complete = m.Event != nil && m.Event.isWhole()
	case KindForgotten:
		complete = m.Forgotten != nil && m.Forgotten.UID != ""
	case KindFaces:
		complete = m.Faces != nil && m.Faces.isWhole()
	case KindForgottenFace:
		complete = m.Gone != nil && m.Gone.Image != ""
	case KindPosition:
		complete = m.Position != nil && m.Position.Stream != ""
	}
	if !complete {
		return fmt.Errorf("%w: kind %q without its content", errIncomplete, m.Kind)
	}
	return nil
}

// isWhole also checks the offsets, which would otherwise fail far from here.
func (r Record) isWhole() bool {
	for _, chunk := range r.Chunks {
		if chunk.Start < 0 || chunk.Start > chunk.End || chunk.End > len(r.Content) || len(chunk.Vector) == 0 {
			return false
		}
	}
	namesFile := r.File != nil && r.File.Computer != "" && r.File.UID != ""
	return r.UID != "" && r.Source != "" && namesFile == (r.Source == event.SourceFile)
}
