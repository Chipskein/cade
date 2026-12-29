package syncpackage

import (
	"bufio"
	"crypto/cipher"
	"errors"
	"fmt"
	"io"
)

// Writer seals what is written to it. Close writes the end mark, without
// which the package is refused.
type Writer struct {
	out    io.Writer
	sealer cipher.AEAD
	header []byte
	held   []byte
	number uint64
}

// NewWriter starts a package on out; random is crypto/rand.Reader.
func NewWriter(out io.Writer, key []byte, random io.Reader) (*Writer, error) {
	header, err := newHeader(key, random)
	if err != nil {
		return nil, err
	}
	sealer, err := newSealer(key, header)
	if err != nil {
		return nil, err
	}
	if _, err := out.Write(header); err != nil {
		return nil, fmt.Errorf("write the package: %w", err)
	}
	return &Writer{out: out, sealer: sealer, header: header}, nil
}

// Write holds the last segment back: only Close knows it is the last.
func (w *Writer) Write(plain []byte) (int, error) {
	w.held = append(w.held, plain...)
	for len(w.held) > segmentSize {
		if err := w.seal(w.held[:segmentSize], false); err != nil {
			return 0, err
		}
		w.held = append(w.held[:0], w.held[segmentSize:]...)
	}
	return len(plain), nil
}

// Close ends the package, without closing what it writes to.
func (w *Writer) Close() error { return w.seal(w.held, true) }

func (w *Writer) seal(plain []byte, last bool) error {
	sealed := w.sealer.Seal(nil, segmentNonce(w.sealer.NonceSize(), w.number, last), plain, w.header)
	w.number++
	if _, err := w.out.Write(sealed); err != nil {
		return fmt.Errorf("write the package: %w", err)
	}
	return nil
}

// Reader opens a package. It returns nothing it has not authenticated, and
// io.EOF only after the end mark.
type Reader struct {
	in     *bufio.Reader
	sealer cipher.AEAD
	header []byte
	plain  []byte
	number uint64
	ended  bool
}

// NewReader reads the header and checks the key.
func NewReader(in io.Reader, key []byte) (*Reader, error) {
	header, err := readHeader(in, key)
	if err != nil {
		return nil, err
	}
	sealer, err := newSealer(key, header)
	if err != nil {
		return nil, err
	}
	return &Reader{in: bufio.NewReader(in), sealer: sealer, header: header}, nil
}

func (r *Reader) Read(out []byte) (int, error) {
	for len(r.plain) == 0 {
		if r.ended {
			return 0, io.EOF
		}
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	copied := copy(out, r.plain)
	r.plain = r.plain[copied:]
	return copied, nil
}

func (r *Reader) open() error {
	sealed := make([]byte, segmentSize+r.sealer.Overhead())
	read, err := io.ReadFull(r.in, sealed)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read the package: %w", err)
	}
	_, peekErr := r.in.Peek(1)
	last := errors.Is(peekErr, io.EOF)
	plain, err := r.sealer.Open(nil, segmentNonce(r.sealer.NonceSize(), r.number, last), sealed[:read], r.header)
	if err != nil {
		return fmt.Errorf("%w: segment %d", ErrDamaged, r.number)
	}
	r.plain, r.ended = plain, last
	r.number++
	return nil
}
