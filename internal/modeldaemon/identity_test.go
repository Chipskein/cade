package modeldaemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/buildinfo"
	"github.com/chipskein/cade/internal/config"
)

func writeModel(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func identify(t *testing.T, build buildinfo.Info, cfg config.Config) Identity {
	t.Helper()
	identity, err := IdentityOf(build, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return identity
}

func TestIdentityChangesWithWhatChangesTheAnswer(t *testing.T) {
	directory := t.TempDir()
	cfg := config.Defaults()
	cfg.Embedding.ModelPath, cfg.Generation.ModelPath = filepath.Join(directory, "e.gguf"), filepath.Join(directory, "g.gguf")
	writeModel(t, cfg.Embedding.ModelPath, "embedding")
	writeModel(t, cfg.Generation.ModelPath, "generation")
	original := identify(t, buildinfo.Info{}, cfg)
	if identify(t, buildinfo.Info{}, cfg) != original {
		t.Fatal("expected the same identity for the same models")
	}
	if identify(t, buildinfo.Info{Commit: "abc"}, cfg) == original {
		t.Error("expected another build to change the identity")
	}
	fewerLayers := cfg
	fewerLayers.Generation.GPULayers = 3
	if identify(t, buildinfo.Info{}, fewerLayers) == original {
		t.Error("expected other settings to change the identity")
	}
	writeModel(t, cfg.Embedding.ModelPath, "another embedding")
	if identify(t, buildinfo.Info{}, cfg) == original {
		t.Error("expected a replaced model to change the identity")
	}
}

func TestIdentityOfAMissingModelNamesIt(t *testing.T) {
	cfg := config.Defaults()
	cfg.Embedding.ModelPath = "/missing/model.gguf"
	if _, err := IdentityOf(buildinfo.Info{}, cfg); err == nil || !strings.Contains(err.Error(), "/missing/model.gguf") {
		t.Fatalf("expected an error naming the model, got %v", err)
	}
}
