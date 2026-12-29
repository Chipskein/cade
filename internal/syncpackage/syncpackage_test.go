package syncpackage

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/chipskein/cade/internal/testcheck"
)

var testKey = bytes.Repeat([]byte{7}, KeySize)

func seal(t *testing.T, plain []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	writer, err := NewWriter(&out, testKey, rand.Reader)
	testcheck.NoError(t, err)
	_, err = writer.Write(plain)
	testcheck.NoError(t, err)
	testcheck.NoError(t, writer.Close())
	return out.Bytes()
}

func open(sealed, key []byte) ([]byte, error) {
	reader, err := NewReader(bytes.NewReader(sealed), key)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(reader)
}

func TestPackagesOfEverySizeComeBack(t *testing.T) {
	for _, size := range []int{0, 1, segmentSize - 1, segmentSize, segmentSize + 1, 2 * segmentSize, 3*segmentSize + 5} {
		plain := make([]byte, size)
		_, _ = rand.Read(plain)
		if got, err := open(seal(t, plain), testKey); err != nil || !bytes.Equal(got, plain) {
			t.Errorf("expected %d bytes back, got %d (err %v)", size, len(got), err)
		}
	}
}

func TestTheSamePlainTextIsNeverSealedTheSame(t *testing.T) {
	plain := bytes.Repeat([]byte("segredo "), 10)
	first, second := seal(t, plain), seal(t, plain)
	if bytes.Equal(first[headerSize:], second[headerSize:]) || bytes.Contains(first, []byte("segredo")) {
		t.Fatal("expected two unrelated ciphertexts without the text")
	}
}

func TestADamagedPackageIsRefused(t *testing.T) {
	sealed := seal(t, make([]byte, 2*segmentSize+10))
	oneSegment := segmentSize + 16
	cases := map[string][]byte{
		"cut in the header":          sealed[:headerSize-1],
		"without segments":           sealed[:headerSize],
		"cut in a segment":           sealed[:len(sealed)-3],
		"without its last segment":   sealed[:headerSize+2*oneSegment],
		"with something after":       append(bytes.Clone(sealed), 0),
		"with segments out of order": swapped(sealed, headerSize, headerSize+oneSegment, oneSegment),
	}
	for name, damaged := range cases {
		if _, err := open(damaged, testKey); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: expected it refused, got %v", name, err)
		}
	}
	for _, at := range []int{len(magic) + 1, headerSize - 1, headerSize, len(sealed) - 1} {
		changed := bytes.Clone(sealed)
		changed[at] ^= 1
		if _, err := open(changed, testKey); err == nil {
			t.Errorf("expected byte %d changed to be noticed", at)
		}
	}
}

func swapped(sealed []byte, first, second, size int) []byte {
	out := bytes.Clone(sealed)
	copy(out[first:first+size], sealed[second:second+size])
	copy(out[second:second+size], sealed[first:first+size])
	return out
}

func TestWhatIsWrongWithAPackageIsNamed(t *testing.T) {
	sealed := seal(t, []byte("x"))
	if _, err := open(sealed, bytes.Repeat([]byte{8}, KeySize)); !errors.Is(err, ErrWrongKey) {
		t.Errorf("expected the wrong key named, got %v", err)
	}
	if _, err := open(sealed, []byte("short")); err == nil {
		t.Error("expected a short key refused")
	}
	for _, other := range [][]byte{nil, []byte("PK\x03\x04 some zip file")} {
		if _, err := open(other, testKey); !errors.Is(err, ErrNotAPackage) {
			t.Errorf("expected %q not taken for a package, got %v", other, err)
		}
	}
	newer := bytes.Clone(sealed)
	newer[len(magic)] = formatVersion + 1
	var newerError NewerFormatError
	if _, err := open(newer, testKey); !errors.As(err, &newerError) || newerError.Version != formatVersion+1 {
		t.Errorf("expected the newer format named, got %v", err)
	}
}

func TestAFileIsWrittenWholeOrNotAtAll(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.cade")
	failure := errors.New("the database is gone")
	if err := WriteFile(path, testKey, rand.Reader, func(io.Writer) error { return failure }); !errors.Is(err, failure) {
		t.Fatalf("expected the failure, got %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("expected nothing left behind, got %v", left)
	}
	write := func(out io.Writer) error { _, err := io.WriteString(out, "changes"); return err }
	testcheck.NoError(t, WriteFile(path, testKey, rand.Reader, write))
	testcheck.OwnerOnly(t, path)
	if err := WriteFile(path, testKey, rand.Reader, write); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected the file already there left alone, got %v", err)
	}
	var got []byte
	err := ReadFile(path, testKey, func(in io.Reader) (err error) { got, err = io.ReadAll(in); return err })
	if err != nil || string(got) != "changes" {
		t.Fatalf("expected the changes, got %q (err %v)", got, err)
	}
}

func TestADamagedFileIsNotReadAtAll(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.cade")
	sealed := seal(t, make([]byte, 2*segmentSize))
	testcheck.NoError(t, os.WriteFile(path, sealed[:len(sealed)-1], 0o600))
	err := ReadFile(path, testKey, func(io.Reader) error { t.Error("expected nothing read"); return nil })
	if !errors.Is(err, ErrDamaged) {
		t.Fatalf("expected the damage found first, got %v", err)
	}
}
