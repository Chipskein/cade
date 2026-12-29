package main

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// networkPackages must stay out of the binary: PRIVACY promises it has no
// network code (CA10). net/url and net/netip only parse text.
// The test lives here so the test cache is dropped when what cade imports changes.
var networkPackages = []string{"net", "net/http", "crypto/tls"}

// typeOnlyImporter needs net just for the net.IP type of one method. The linker
// drops every function that dials, listens or resolves names.
const typeOnlyImporter = "golang.org/x/sys/windows"

// supportedSystems are all checked on any machine: the packages differ by
// system, and Linux alone missed the one Windows links.
var supportedSystems = []string{"linux", "darwin", "freebsd", "windows"}

func TestBinaryHasNoNetworkCode(t *testing.T) {
	for _, system := range supportedSystems {
		t.Run(system, func(t *testing.T) {
			for _, line := range linkedImports(t, system) {
				importer, imports, _ := strings.Cut(line, " ")
				if name := networkImport(importer, strings.Fields(imports)); name != "" {
					t.Errorf("on %s cade links %q through %s; leave that import out", system, name, importer)
				}
			}
		})
	}
}

func TestNetworkImportAllowsOnlyTheTypeOnlyImporter(t *testing.T) {
	cases := []struct {
		importer, imported, want string
	}{
		{typeOnlyImporter, "net", ""},
		{typeOnlyImporter, "net/http", "net/http"},
		{"example.com/client", "net", "net"},
		{"example.com/parser", "net/url", ""},
	}
	for _, c := range cases {
		if got := networkImport(c.importer, []string{"fmt", c.imported}); got != c.want {
			t.Errorf("networkImport(%q, %q) = %q, want %q", c.importer, c.imported, got, c.want)
		}
	}
}

// linkedImports lists every package cade links on system, one per line,
// followed by what it imports.
func linkedImports(t *testing.T, system string) []string {
	t.Helper()
	list := exec.Command("go", "list", "-deps", "-tags", "sqlite_fts5",
		"-f", `{{.ImportPath}} {{join .Imports " "}}`, ".")
	list.Env = append(os.Environ(), "GOOS="+system, "GOARCH=amd64", "CGO_ENABLED=1")
	output, err := list.Output()
	if err != nil {
		t.Fatalf("list what cade links on %s: %v", system, err)
	}
	return strings.Split(strings.TrimSpace(string(output)), "\n")
}

// networkImport returns the network package importer brings in, or "".
func networkImport(importer string, imports []string) string {
	for _, name := range imports {
		allowed := importer == typeOnlyImporter && name == "net"
		if slices.Contains(networkPackages, name) && !allowed {
			return name
		}
	}
	return ""
}
