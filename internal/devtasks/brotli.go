package devtasks

import (
	"fmt"
	"os"
	"path/filepath"
)

// The brotli module's http.go offers helpers for HTTP servers and imports
// net/http, which linked Go's network code into cade although nothing calls
// it. PRIVACY promises a binary without network code, so go.mod replaces the
// module with brotliDir: the pinned module without that file.
const (
	// BrotliVersion must match the require line of go.mod.
	BrotliVersion  = "v1.2.6"
	brotliModule   = "github.com/andybalholm/brotli"
	brotliDir      = "third_party/brotli"
	brotliHTTPFile = "http.go"
	// brotliStampFile is written last, so an interrupted copy or a version
	// bump rebuilds the directory.
	brotliStampFile = brotliDir + "/.cade-stamp"
	brotliStamp     = BrotliVersion + "-without-" + brotliHTTPFile
)

// brotliPackages are the module's directories cade builds: the root and the
// package it imports.
var brotliPackages = []string{".", "matchfinder"}

// EnsureBrotli builds brotliDir unless it is current.
func (t *Tasks) EnsureBrotli() error {
	if stamp, err := os.ReadFile(t.path(brotliStampFile)); err == nil && string(stamp) == brotliStamp {
		return nil
	}
	source, err := t.moduleSourceDir(brotliModule + "@" + BrotliVersion)
	if err != nil {
		return err
	}
	if err := copyBrotli(source, t.path(brotliDir)); err != nil {
		return fmt.Errorf("copy brotli from %q: %w", source, err)
	}
	return os.WriteFile(t.path(brotliStampFile), []byte(brotliStamp), 0o644)
}

// copyBrotli replaces target with the packages of source, minus http.go.
func copyBrotli(source, target string) error {
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	for _, name := range brotliPackages {
		packageDir := filepath.Join(target, name)
		if err := os.MkdirAll(packageDir, 0o755); err != nil {
			return err
		}
		if err := copyPackageFiles(filepath.Join(source, name), packageDir); err != nil {
			return err
		}
	}
	return os.Remove(filepath.Join(target, brotliHTTPFile))
}
