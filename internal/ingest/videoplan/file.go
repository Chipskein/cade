package videoplan

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
)

// randomAccessFile is a file read in parts, as a video is.
type randomAccessFile interface {
	fs.File
	io.ReaderAt
}

func openFile(files fs.FS, path string) (randomAccessFile, error) {
	file, err := files.Open(path)
	if err != nil {
		return nil, err
	}
	random, supported := file.(randomAccessFile)
	if !supported {
		_ = file.Close()
		return nil, fmt.Errorf("file %q of type %T, expected one that reads at any offset", path, file)
	}
	return random, nil
}

// hashOf identifies a video by its bytes, without holding them in memory.
func hashOf(ctx context.Context, files fs.FS, path string) (string, error) {
	file, err := files.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, cancellable{ctx: ctx, from: file}); err != nil {
		return "", fmt.Errorf("hash %q: %w", path, err)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// cancellable stops reading when the run is cancelled: hashing gigabytes takes
// seconds.
type cancellable struct {
	ctx  context.Context
	from io.Reader
}

func (c cancellable) Read(buffer []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.from.Read(buffer)
}
