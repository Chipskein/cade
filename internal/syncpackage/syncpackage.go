// Package syncpackage is the encrypted file that takes changes to a computer
// this one cannot reach (#124): on a USB stick, or through a folder of
// someone else's cloud, which then sees only its size.
package syncpackage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// KeySize is the length of the key the user takes to each computer.
const KeySize = 32

// A package is a header and segments. Each file has a key of its own, derived
// from the user's with the header's salt, so numbering the segments never
// repeats a nonce. The nonce of the last segment says so: a file cut short is
// told from a whole one.
const (
	magic           = "CADESYNC"
	formatVersion   = 1
	saltSize        = 32
	keyCheckSize    = 8
	headerSize      = len(magic) + 1 + saltSize + keyCheckSize
	segmentSize     = 64 << 10
	lastSegmentMark = 1

	segmentKeyPurpose = "cade sync package: segments"
	keyCheckPurpose   = "cade sync package: key check"
)

var (
	// ErrNotAPackage means the file was not written by `cade sync pack`.
	ErrNotAPackage = errors.New("not a cade sync package")
	// ErrWrongKey means the package was made with another key.
	ErrWrongKey = errors.New("the package was made with another key")
	// ErrDamaged means the file changed, or lost its end, since it was made.
	ErrDamaged = errors.New("the package is damaged or incomplete")
)

// NewerFormatError means a newer cade made the package.
type NewerFormatError struct{ Version int }

func (e NewerFormatError) Error() string {
	return fmt.Sprintf("the package has format %d and this cade reads up to %d; update cade", e.Version, formatVersion)
}

// newSealer derives what the segments of the file with header are sealed with.
func newSealer(key, header []byte) (cipher.AEAD, error) {
	segmentKey, err := derive(key, header, segmentKeyPurpose, KeySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(segmentKey)
	if err != nil {
		return nil, fmt.Errorf("prepare the cipher of the package: %w", err)
	}
	return cipher.NewGCM(block)
}

func derive(key, header []byte, purpose string, size int) ([]byte, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("the package key has %d bytes, expected %d", len(key), KeySize)
	}
	salt := header[len(magic)+1 : len(magic)+1+saltSize]
	derived, err := hkdf.Key(sha256.New, key, salt, purpose, size)
	if err != nil {
		return nil, fmt.Errorf("derive the key of the package: %w", err)
	}
	return derived, nil
}

func newHeader(key []byte, random io.Reader) ([]byte, error) {
	header := make([]byte, headerSize)
	copy(header, magic)
	header[len(magic)] = formatVersion
	if _, err := io.ReadFull(random, header[len(magic)+1:len(magic)+1+saltSize]); err != nil {
		return nil, fmt.Errorf("draw the salt of the package: %w", err)
	}
	check, err := derive(key, header, keyCheckPurpose, keyCheckSize)
	copy(header[headerSize-keyCheckSize:], check)
	return header, err
}

func readHeader(in io.Reader, key []byte) ([]byte, error) {
	header := make([]byte, headerSize)
	read, err := io.ReadFull(in, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("read the package: %w", err)
	}
	switch {
	case read < len(magic) || string(header[:len(magic)]) != magic:
		return nil, ErrNotAPackage
	case int(header[len(magic)]) > formatVersion:
		return nil, NewerFormatError{Version: int(header[len(magic)])}
	case read < headerSize:
		return nil, fmt.Errorf("%w: %d bytes, not even its header", ErrDamaged, read)
	}
	check, err := derive(key, header, keyCheckPurpose, keyCheckSize)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(check, header[headerSize-keyCheckSize:]) != 1 {
		return nil, ErrWrongKey
	}
	return header, nil
}

// segmentNonce numbers the segments, marking the last one.
func segmentNonce(size int, number uint64, last bool) []byte {
	nonce := make([]byte, size)
	binary.BigEndian.PutUint64(nonce, number)
	if last {
		nonce[size-1] = lastSegmentMark
	}
	return nonce
}
