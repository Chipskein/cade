package main

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// networkPackages must stay out of the binary: PRIVACY promises it has no
// network code (CA10). net/url and net/netip only parse text.
// The test lives here so the test cache is dropped when what cade imports changes.
var networkPackages = []string{"net", "net/http", "crypto/tls"}

func TestBinaryHasNoNetworkCode(t *testing.T) {
	output, err := exec.Command("go", "list", "-deps", "-tags", "sqlite_fts5", ".").Output()
	if err != nil {
		t.Fatalf("list what cade links: %v", err)
	}
	linked := strings.Fields(string(output))
	for _, name := range networkPackages {
		if slices.Contains(linked, name) {
			t.Errorf("cade links %q; find what imports it with `go mod why` and leave it out", name)
		}
	}
}
