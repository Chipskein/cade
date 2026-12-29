// Package doctor checks an installation for `cade doctor`: the config
// file, the models, SQLite's keyword search, the database and every
// configured source path. It reports problems as codes; the CLI words
// them in the user's language and says how to fix each one.
package doctor

import (
	"io/fs"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/storage"
)

// Subject is what a finding is about.
type Subject int

const (
	SubjectConfigFile Subject = iota
	SubjectEmbeddingModel
	SubjectGenerationModel
	SubjectVisionProjector
	SubjectSpeechModel
	SubjectSpeechProjector
	SubjectFaceDetector
	SubjectFaceRecognizer
	SubjectKeywordSearch
	SubjectDatabase
	SubjectSource
	SubjectEncryption
)

// Severity orders findings: warnings leave cade usable, failures do not.
type Severity int

const (
	SeverityOK Severity = iota
	SeverityWarning
	SeverityFailure
)

// Finding is one checked item and what, if anything, is wrong with it.
type Finding struct {
	Subject Subject
	// Source is the ingestion source of a SubjectSource finding ("git").
	Source string
	// Setting is the config key that sets Path ("generation.model_path").
	Setting string
	Path    string
	Problem Problem
	// Database and ConfiguredModel detail a SubjectDatabase finding.
	Database        storage.DatabaseState
	ConfiguredModel string
	// PairedModelPath, PairedModelLength and ProjectorLength detail a
	// SubjectVisionProjector pairing-mismatch finding: the generation
	// model's path, the length of the vectors it reads (e.g. 2560), and
	// the length of the ones the projector writes (e.g. 2048).
	PairedModelPath   string
	PairedModelLength uint32
	ProjectorLength   uint32
	// Encryption details a SubjectEncryption finding.
	Encryption Encryption
}

// Encryption is what the CLI learned looking for the database's key
// (#111), which Diagnose cannot look for itself: the key lives outside
// the filesystem it reads.
type Encryption struct {
	Encrypted bool
	// KeyLocation is where the key was found; KeyError why it was not,
	// or why the database rejected it.
	KeyLocation string
	KeyError    string
	// PlainCopies counts the database copies still in plain text.
	PlainCopies int
}

// Severity is the finding's problem's severity.
func (f Finding) Severity() Severity {
	return f.Problem.Severity()
}

// Diagnose checks everything cfg points at. fsys is rooted at "/" (see
// rootfs); database comes from reading the database without opening it
// as a store, so diagnosing never migrates it.
//
//	findings := doctor.Diagnose(os.DirFS("/"), configPath, cfg, state, encryption)
func Diagnose(fsys fs.FS, configPath string, cfg config.Config, database storage.DatabaseState, encryption Encryption) []Finding {
	generation := checkModel(fsys, SubjectGenerationModel, "generation.model_path", cfg.Generation.ModelPath)
	findings := []Finding{
		checkConfigFile(fsys, configPath),
		checkModel(fsys, SubjectEmbeddingModel, "embedding.model_path", cfg.Embedding.ModelPath),
		generation,
		checkKeywordSearch(database),
		checkDatabase(cfg, database),
		checkEncryption(encryption),
	}
	if gates := checkThresholdCalibration(cfg, database); gates.Problem != ProblemNone {
		findings = append(findings, gates)
	}
	// Only `ingest` with images, audio or faces on loads these models; without them
	// a missing file is not a problem.
	if cfg.Sources.Images {
		findings = append(findings, checkVisionProjector(fsys, cfg, generation)...)
	}
	if cfg.Sources.Audio {
		findings = append(findings, checkModel(fsys, SubjectSpeechModel, "audio.model_path", cfg.Audio.ModelPath),
			checkModel(fsys, SubjectSpeechProjector, "audio.projector_path", cfg.Audio.ProjectorPath))
	}
	if cfg.Sources.Faces {
		findings = append(findings, checkFaceModel(fsys, SubjectFaceDetector, "faces.detector_path", cfg.Faces.DetectorPath),
			checkFaceModel(fsys, SubjectFaceRecognizer, "faces.recognizer_path", cfg.Faces.RecognizerPath))
	}
	return append(findings, checkSources(fsys, cfg.Sources)...)
}

// checkVisionProjector reports the projector file itself, and, once it and
// the generation model both exist and are GGUFs, whether the two were
// released together.
func checkVisionProjector(fsys fs.FS, cfg config.Config, generation Finding) []Finding {
	projector := checkModel(fsys, SubjectVisionProjector, "vision.projector_path", cfg.Vision.ProjectorPath)
	if generation.Problem != ProblemNone || projector.Problem != ProblemNone {
		return []Finding{projector}
	}
	if mismatch := checkVisionPairing(fsys, cfg.Generation.ModelPath, cfg.Vision.ProjectorPath); mismatch.Problem != ProblemNone {
		return []Finding{projector, mismatch}
	}
	return []Finding{projector}
}

// ConfiguredCalibration is the gates cfg searches with, for its embedding
// model.
func ConfiguredCalibration(cfg config.Config) storage.ThresholdCalibration {
	return storage.ThresholdCalibration{Model: cfg.Embedding.ModelName(), MaxDistance: cfg.Retrieval.MaxDistance,
		MaxBestDistance: cfg.Retrieval.MaxBestDistance}
}

// checkThresholdCalibration flags gates set for another embedding model;
// the finding's Database carries the model they were set for.
func checkThresholdCalibration(cfg config.Config, database storage.DatabaseState) Finding {
	current := ConfiguredCalibration(cfg)
	calibration := database.ThresholdCalibration.OrIndexedWith(database.EmbeddingModel, current)
	if !database.Exists || database.Unreadable || !calibration.OutdatedFor(current) {
		return Finding{}
	}
	database.ThresholdCalibration = calibration
	return Finding{Subject: SubjectDatabase, Setting: thresholdSettings, Path: cfg.DatabasePath,
		Problem: ProblemThresholdModelMismatch, Database: database, ConfiguredModel: current.Model}
}

const thresholdSettings = "retrieval.max_distance, retrieval.max_best_distance"

// CountBySeverity counts the findings of severity.
func CountBySeverity(findings []Finding, severity Severity) int {
	count := 0
	for _, finding := range findings {
		if finding.Severity() == severity {
			count++
		}
	}
	return count
}
