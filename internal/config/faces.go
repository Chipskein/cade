package config

import (
	"errors"
	"path/filepath"
)

// FacesConfig locates the models that find faces in photos and compare them
// (#23), which only `ingest` loads. Both run on the CPU.
type FacesConfig struct {
	// DetectorPath is the YuNet ONNX file, which finds the faces.
	DetectorPath string `json:"detector_path"`
	// RecognizerPath is the SFace ONNX file, which turns each into the vector
	// that is compared.
	RecognizerPath string `json:"recognizer_path"`
}

// ModelName identifies the pair by its file names: vectors of two recognizers
// cannot be compared.
//
//	cfg.Faces.ModelName() // "yunet.onnx+sface.onnx"
func (faces FacesConfig) ModelName() string {
	return filepath.Base(faces.DetectorPath) + "+" + filepath.Base(faces.RecognizerPath)
}

// A photo takes 0.2 to 0.6 s on a 6-core CPU (docs/BENCHMARKS.md): 500 keep
// the first ingestion under ~5 minutes, 5000 under an hour with no one waiting.
const (
	defaultMaxFaceImagesPerRun           = 500
	defaultBackgroundMaxFaceImagesPerRun = 5000
)

func defaultFaces() FacesConfig {
	return FacesConfig{DetectorPath: defaultFaceDetectorPath, RecognizerPath: defaultFaceRecognizerPath}
}

var errFacesWithoutImages = errors.New("sources.faces is true with sources.images false, expected both on: " +
	"faces are searched only in the image files that sources.images reads")

// validateFaces rejects settings that would find nothing, a mistake that would
// otherwise only show as people never being found.
func (c Config) validateFaces() error {
	if !c.Sources.Faces {
		return nil
	}
	if !c.Sources.Images {
		return errFacesWithoutImages
	}
	return expectPositive("sources.faces", []namedLimit{
		{"ingest.max_face_images_per_run", int64(c.Ingest.MaxFaceImagesPerRun)},
		{"ingest.background.max_face_images_per_run", int64(c.Ingest.Background.MaxFaceImagesPerRun)},
	})
}
