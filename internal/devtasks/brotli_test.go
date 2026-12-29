package devtasks

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const brotliDownloadCommand = "go mod download -json github.com/andybalholm/brotli@v1.2.6"

// newBrotliWorld is a testWorld without brotli built, whose module cache
// holds files of a fake brotli module.
func newBrotliWorld(t *testing.T, files ...string) *testWorld {
	t.Helper()
	world := newTestWorld(t)
	if err := os.RemoveAll(filepath.Join(world.root, brotliDir)); err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		world.writeFile(t, "modcache/"+name, "upstream "+name)
	}
	download, err := json.Marshal(moduleDownload{Dir: filepath.Join(world.root, "modcache")})
	if err != nil {
		t.Fatal(err)
	}
	world.runner.Outputs[brotliDownloadCommand] = string(download)
	return world
}

func brotliFileExists(world *testWorld, name string) bool {
	_, err := os.Stat(filepath.Join(world.root, brotliDir, name))
	return err == nil
}

func TestEnsureBrotliSkipsACurrentCopy(t *testing.T) {
	world := newTestWorld(t)
	if err := world.tasks().EnsureBrotli(); err != nil || len(world.runner.Commands) != 0 {
		t.Errorf("err %v, commands %q; want nothing run", err, world.runner.Lines())
	}
}

func TestEnsureBrotliCopiesTheModuleWithoutItsHTTPHelpers(t *testing.T) {
	world := newBrotliWorld(t, "reader.go", "http.go", "http_test.go", "go.mod", "LICENSE", "matchfinder/m0.go", "flate/writer.go")
	if err := world.tasks().EnsureBrotli(); err != nil {
		t.Fatal(err)
	}
	assertLines(t, world.runner.Lines(), brotliDownloadCommand)
	for _, name := range []string{"reader.go", "go.mod", "LICENSE", "matchfinder/m0.go"} {
		if !brotliFileExists(world, name) {
			t.Errorf("%s not copied, want it in %s", name, brotliDir)
		}
	}
	for _, name := range []string{"http.go", "http_test.go", "flate"} {
		if brotliFileExists(world, name) {
			t.Errorf("%s copied, want it left out of %s", name, brotliDir)
		}
	}
	if err := world.tasks().EnsureBrotli(); err != nil || len(world.runner.Commands) != 1 {
		t.Errorf("err %v, commands %q; want the second call to find the copy current", err, world.runner.Lines())
	}
}

// A version that moved the HTTP helpers elsewhere must be looked at, not
// copied with net/http still inside.
func TestEnsureBrotliFailsWithoutTheFileItRemoves(t *testing.T) {
	world := newBrotliWorld(t, "reader.go", "go.mod", "matchfinder/m0.go")
	err := world.tasks().EnsureBrotli()
	if err == nil || !strings.Contains(err.Error(), brotliHTTPFile) {
		t.Fatalf("err = %v, want it to name %s", err, brotliHTTPFile)
	}
	if brotliFileExists(world, ".cade-stamp") {
		t.Error("stamp written after a failed copy, want the next run to retry")
	}
}

func TestBrotliVersionMatchesGoMod(t *testing.T) {
	goMod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{brotliModule + " " + BrotliVersion, "replace " + brotliModule + " => ./" + brotliDir} {
		if !strings.Contains(string(goMod), want) {
			t.Errorf("go.mod does not contain %q", want)
		}
	}
}

// The targets build brotliDir, so they must compile before it exists: on a
// fresh clone `go tool mage` would otherwise fail on the missing directory.
func TestTargetsDoNotImportWhatTheyBuild(t *testing.T) {
	output, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, built := range []string{brotliModule, goSQLite3Module} {
		if strings.Contains(string(output), built) {
			t.Errorf("devtasks depends on %s, which its own targets build", built)
		}
	}
}
