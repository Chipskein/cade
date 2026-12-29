package modeldaemon

import (
	"fmt"
	"os"

	"github.com/chipskein/cade/internal/buildinfo"
	"github.com/chipskein/cade/internal/config"
)

// Identity is everything outside the prompt that decides what the models
// answer. The daemon only serves an ask whose identity equals its own, so a
// changed configuration or a new build never gets the old one's answers.
type Identity struct {
	Build      buildinfo.Info `json:"build"`
	Embedding  ModelIdentity  `json:"embedding"`
	Generation ModelIdentity  `json:"generation"`
}

// ModelIdentity tells a model file and how it runs from any other. Size and
// time stand for the content, which is too large to hash on every ask.
type ModelIdentity struct {
	Settings   config.ModelConfig `json:"settings"`
	Bytes      int64              `json:"bytes"`
	ModifiedNS int64              `json:"modified_ns"`
}

// IdentityOf describes the models cfg configures, as this build runs them.
//
//	identity, err := modeldaemon.IdentityOf(buildinfo.Read(), cfg)
func IdentityOf(build buildinfo.Info, cfg config.Config) (Identity, error) {
	embedding, err := identifyModel(cfg.Embedding.ModelConfig)
	if err != nil {
		return Identity{}, err
	}
	generation, err := identifyModel(cfg.Generation)
	return Identity{Build: build, Embedding: embedding, Generation: generation}, err
}

func identifyModel(settings config.ModelConfig) (ModelIdentity, error) {
	info, err := os.Stat(settings.ModelPath)
	if err != nil {
		return ModelIdentity{}, fmt.Errorf("find the model %q: %w", settings.ModelPath, err)
	}
	return ModelIdentity{Settings: settings, Bytes: info.Size(), ModifiedNS: info.ModTime().UnixNano()}, nil
}
