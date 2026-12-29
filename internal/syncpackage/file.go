package syncpackage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/chipskein/cade/internal/privatefile"
)

const (
	packageFileMode   = 0o600
	partialPackageTag = ".part-*"
)

// WriteFile creates the package path with what write writes, whole or not at
// all. A file already there is left alone.
//
//	err := syncpackage.WriteFile("/media/usb/desktop.cade", key, rand.Reader, side.Pack)
func WriteFile(path string, key []byte, random io.Reader, write func(io.Writer) error) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("write the package %q: %w", path, os.ErrExist)
	}
	partial, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+partialPackageTag)
	if err != nil {
		return fmt.Errorf("create the package: %w", err)
	}
	// After the rename there is nothing left under this name.
	defer os.Remove(partial.Name())
	err = writeSealed(partial, key, random, write)
	if err := errors.Join(err, partial.Close()); err != nil {
		return err
	}
	if err := privatefile.Restrict(partial.Name(), packageFileMode); err != nil {
		return fmt.Errorf("restrict the package %q: %w", path, err)
	}
	return os.Rename(partial.Name(), path)
}

func writeSealed(file *os.File, key []byte, random io.Reader, write func(io.Writer) error) error {
	sealed, err := NewWriter(file, key, random)
	if err != nil {
		return err
	}
	if err := write(sealed); err != nil {
		return err
	}
	// The stick may be pulled out as soon as the command ends.
	return errors.Join(sealed.Close(), file.Sync())
}

// ReadFile gives read the content of the package path, after checking all of
// it: a damaged package stores nothing.
func ReadFile(path string, key []byte, read func(io.Reader) error) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open the package: %w", err)
	}
	defer file.Close()
	whole, err := NewReader(file, key)
	if err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, whole); err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("go back to the start of the package %q: %w", path, err)
	}
	content, err := NewReader(file, key)
	if err != nil {
		return err
	}
	return read(content)
}
