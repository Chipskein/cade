package homepath

import (
	"path/filepath"
	"testing"
)

func TestDataDirForFollowsEachSystem(t *testing.T) {
	cases := map[string]string{"linux": "~/.local/share/cade", "freebsd": "~/.local/share/cade",
		"darwin": "~/.local/share/cade", "windows": "~/AppData/Local/cade"}
	for goos, want := range cases {
		if got := DataDirFor(goos); got != want {
			t.Errorf("DataDirFor(%q) = %q, want %q", goos, got, want)
		}
	}
}

func TestExpandInWritesSlashes(t *testing.T) {
	if got := ExpandIn("~/notes/a", filepath.FromSlash("C:/Users/me")); got != "C:/Users/me/notes/a" {
		t.Fatalf("expected C:/Users/me/notes/a, got %q", got)
	}
}

func TestExpandInOnlyTouchesALeadingTilde(t *testing.T) {
	cases := map[string]string{"~": "/h", "~/x/y": "/h/x/y", "/abs": "/abs", "rel/~": "rel/~"}
	for input, expected := range cases {
		if got := ExpandIn(input, "/h"); got != expected {
			t.Errorf("ExpandIn(%q) = %q, expected %q", input, got, expected)
		}
	}
}
