package doctor

import (
	"bytes"
	"io"
	"io/fs"
	"path"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/gguf"
	"github.com/chipskein/cade/internal/rootfs"
)

// GGUF metadata that says whether a projector fits a generation model. Not
// general.size_label: in a projector it counts the projector's own parameters
// ("334M"), so the right pair looked wrong.
const (
	architectureKey       = "general.architecture"
	embeddingLengthSuffix = ".embedding_length"
	projectionLengthKey   = "clip.vision.projection_dim"
)

// File signatures: only these few bytes are read, never the content.
var (
	ggufMagic   = []byte("GGUF")
	sqliteMagic = []byte("SQLite format 3\x00")
	// ONNX has no signature: this is the tag of its first field, the format's
	// version, which an error page saved as the model does not start with.
	onnxFirstTag = []byte{0x08}
)

// sourceCheck knows how to verify one source's configured targets.
type sourceCheck struct {
	source  string
	setting string
	targets []string
	verify  func(fsys fs.FS, target string) Problem
}

func checkConfigFile(fsys fs.FS, configPath string) Finding {
	finding := Finding{Subject: SubjectConfigFile, Path: configPath}
	if requireKind(fsys, configPath, false) != ProblemNone {
		finding.Problem = ProblemNoConfigFile
	}
	return finding
}

func checkModel(fsys fs.FS, subject Subject, setting, modelPath string) Finding {
	return Finding{Subject: subject, Setting: setting, Path: modelPath, Problem: requireHeader(fsys, modelPath, ggufMagic, ProblemNotGGUF)}
}

// checkFaceModel checks one of the two ONNX files of sources.faces (#23).
func checkFaceModel(fsys fs.FS, subject Subject, setting, modelPath string) Finding {
	return Finding{Subject: subject, Setting: setting, Path: modelPath, Problem: requireHeader(fsys, modelPath, onnxFirstTag, ProblemNotONNX)}
}

// checkVisionPairing compares the length of the vectors the projector writes
// with the one the generation model reads; it stays quiet when either file
// does not say.
func checkVisionPairing(fsys fs.FS, generationPath, projectorPath string) Finding {
	finding := Finding{Subject: SubjectVisionProjector, Setting: "vision.projector_path", Path: projectorPath}
	architecture := readGGUFKey(fsys, generationPath, architectureKey, gguf.ReadStringMetadata)
	modelLength := readGGUFKey(fsys, generationPath, architecture+embeddingLengthSuffix, gguf.ReadUint32Metadata)
	projectorLength := readGGUFKey(fsys, projectorPath, projectionLengthKey, gguf.ReadUint32Metadata)
	if modelLength == 0 || projectorLength == 0 || modelLength == projectorLength {
		return finding
	}
	finding.Problem = ProblemVisionModelMismatch
	finding.PairedModelPath, finding.PairedModelLength, finding.ProjectorLength = generationPath, modelLength, projectorLength
	return finding
}

// readGGUFKey is the value of key in target, or zero when the file can't be
// opened, isn't a GGUF, or lacks the key.
func readGGUFKey[T any](fsys fs.FS, target, key string, read func(io.Reader, ...string) (map[string]T, error)) T {
	var absent T
	file, err := fsys.Open(rootfs.Name(target))
	if err != nil {
		return absent
	}
	defer file.Close()
	metadata, err := read(file, key)
	if err != nil {
		return absent
	}
	return metadata[key]
}

func checkSources(fsys fs.FS, sources config.SourcesConfig) []Finding {
	checks := []sourceCheck{
		{source: "git", setting: "sources.git_repositories", targets: sources.GitRepositories, verify: verifyGitRepository},
		{source: "browser", setting: "sources.browser_histories", targets: sources.BrowserHistories, verify: verifyBrowserHistory},
		{source: "file", setting: "sources.directories", targets: sources.Directories, verify: verifyDirectory},
		{source: "teams", setting: "sources.teams_indexeddb_dirs", targets: sources.TeamsIndexedDBDirs, verify: verifyLevelDB},
	}
	var findings []Finding
	for _, check := range checks {
		for _, target := range check.targets {
			findings = append(findings, Finding{Subject: SubjectSource, Source: check.source, Setting: check.setting, Path: target, Problem: check.verify(fsys, target)})
		}
	}
	if len(findings) == 0 {
		return []Finding{{Subject: SubjectSource, Problem: ProblemNoSources}}
	}
	return findings
}

func verifyGitRepository(fsys fs.FS, target string) Problem {
	return requireEntry(fsys, target, ".git", ProblemNotGitRepository)
}

func verifyBrowserHistory(fsys fs.FS, target string) Problem {
	return requireHeader(fsys, target, sqliteMagic, ProblemNotSQLite)
}

func verifyDirectory(fsys fs.FS, target string) Problem {
	return requireKind(fsys, target, true)
}

// verifyLevelDB looks for CURRENT, which every LevelDB directory has.
func verifyLevelDB(fsys fs.FS, target string) Problem {
	return requireEntry(fsys, target, "CURRENT", ProblemNotLevelDB)
}

// requireKind checks that target exists and is a directory (or a file).
func requireKind(fsys fs.FS, target string, directory bool) Problem {
	info, err := fs.Stat(fsys, rootfs.Name(target))
	switch {
	case err != nil:
		return ProblemMissing
	case directory && !info.IsDir():
		return ProblemNotADirectory
	case !directory && info.IsDir():
		return ProblemNotAFile
	}
	return ProblemNone
}

// requireEntry checks that the directory target holds entry.
func requireEntry(fsys fs.FS, target, entry string, absent Problem) Problem {
	if problem := requireKind(fsys, target, true); problem != ProblemNone {
		return problem
	}
	if _, err := fs.Stat(fsys, path.Join(rootfs.Name(target), entry)); err != nil {
		return absent
	}
	return ProblemNone
}

// requireHeader checks that the file target starts with magic.
func requireHeader(fsys fs.FS, target string, magic []byte, mismatch Problem) Problem {
	if problem := requireKind(fsys, target, false); problem != ProblemNone {
		return problem
	}
	file, err := fsys.Open(rootfs.Name(target))
	if err != nil {
		return ProblemMissing
	}
	defer file.Close()
	header := make([]byte, len(magic))
	if _, err := io.ReadFull(file, header); err != nil || !bytes.Equal(header, magic) {
		return mismatch
	}
	return ProblemNone
}
