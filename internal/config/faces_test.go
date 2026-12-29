package config

import (
	"errors"
	"strings"
	"testing"
)

func withFaces(cfg Config) Config {
	cfg.Sources.Faces, cfg.Sources.Images = true, true
	return cfg
}

func TestFacesAreOffByDefault(t *testing.T) {
	cfg := Defaults()
	if cfg.Sources.Faces {
		t.Error("sources.faces must start off: it keeps biometric data")
	}
	if err := withFaces(cfg).validate(); err != nil {
		t.Errorf("the defaults must be valid with faces on: %v", err)
	}
}

func TestFacesNeedImages(t *testing.T) {
	cfg := Defaults()
	cfg.Sources.Faces = true
	if err := cfg.validate(); !errors.Is(err, errFacesWithoutImages) {
		t.Errorf("without images: %v", err)
	}
}

func TestFaceLimitsAreCheckedOnlyWhenOn(t *testing.T) {
	breakings := map[string]func(*IngestConfig){
		"ingest.max_face_images_per_run is 0":             func(i *IngestConfig) { i.MaxFaceImagesPerRun = 0 },
		"ingest.background.max_face_images_per_run is -1": func(i *IngestConfig) { i.Background.MaxFaceImagesPerRun = -1 },
	}
	for want, breakLimit := range breakings {
		cfg := Defaults()
		breakLimit(&cfg.Ingest)
		if err := cfg.validate(); err != nil {
			t.Errorf("off: %v", err)
		}
		if err := withFaces(cfg).validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q, got %v", want, err)
		}
	}
}

func TestBackgroundRunsSearchMorePhotos(t *testing.T) {
	cfg := Defaults()
	if got := cfg.WithBackgroundLimits().Ingest.MaxFaceImagesPerRun; got != cfg.Ingest.Background.MaxFaceImagesPerRun {
		t.Errorf("limit = %d, expected %d", got, cfg.Ingest.Background.MaxFaceImagesPerRun)
	}
}

func TestFaceModelNameTellsBothFiles(t *testing.T) {
	faces := FacesConfig{DetectorPath: "/models/find.onnx", RecognizerPath: "/models/compare.onnx"}
	if got := faces.ModelName(); got != "find.onnx+compare.onnx" {
		t.Errorf("name = %q", got)
	}
}

func TestFacePathsExpandHome(t *testing.T) {
	cfg, err := Defaults().expandPaths()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg.Faces.DetectorPath+cfg.Faces.RecognizerPath, "~") {
		t.Errorf("paths = %+v", cfg.Faces)
	}
}
