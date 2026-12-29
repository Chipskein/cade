package cli

import (
	"fmt"
	"path"

	"github.com/chipskein/cade/internal/dbkey"
	"github.com/chipskein/cade/internal/doctor"
)

// problemWording says what a problem means and how to fix it, in each
// language; the finding supplies the values it names.
type problemWording func(finding doctor.Finding, language Language) string

var problemWordings = map[doctor.Problem]problemWording{
	doctor.ProblemNoConfigFile:           fixed("não existe, valem os padrões; rode `cade init`", "does not exist, defaults apply; run `cade init`"),
	doctor.ProblemNoSources:              fixed("nenhuma fonte configurada; rode `cade init` ou edite `sources`", "no source configured; run `cade init` or edit `sources`"),
	doctor.ProblemNoDatabase:             fixed("ainda não existe; o primeiro `cade ingest` cria", "does not exist yet; the first `cade ingest` creates it"),
	doctor.ProblemThresholdModelMismatch: thresholdModelWording,
	doctor.ProblemVisionModelMismatch:    visionModelMismatchWording,
	doctor.ProblemEmptyVectorSlots:       emptyVectorSlotsWording,
	doctor.ProblemMissing:                missingWording,
	doctor.ProblemNotAFile:               withSetting("é um diretório; `%s` espera um arquivo", "is a directory; `%s` expects a file"),
	doctor.ProblemNotADirectory: withSetting("não é um diretório; `%s` espera um diretório",
		"is not a directory; `%s` expects a directory"),
	doctor.ProblemNotGGUF: fixed("não é um modelo GGUF (download incompleto?); rode `go tool mage models` de novo",
		"is not a GGUF model (incomplete download?); run `go tool mage models` again"),
	doctor.ProblemNotONNX: fixed("não é um modelo ONNX (download incompleto?); rode `go tool mage faceModels` de novo",
		"is not an ONNX model (incomplete download?); run `go tool mage faceModels` again"),
	doctor.ProblemNotSQLite: fixed("não é um histórico do Chrome (History) nem do Firefox (places.sqlite)",
		"is not a Chrome (History) or Firefox (places.sqlite) history"),
	doctor.ProblemNotGitRepository: fixed("não é um repositório git (não tem .git)", "is not a git repository (no .git)"),
	doctor.ProblemNotLevelDB: fixed("não é um IndexedDB do Chrome (não tem CURRENT)",
		"is not a Chrome IndexedDB (no CURRENT)"),
	doctor.ProblemNoFTS5: fixed("SQLite sem FTS5: este binário não foi compilado com `go tool mage build`; compile de novo",
		"SQLite without FTS5: this binary was not built with `go tool mage build`; rebuild it"),
	doctor.ProblemSchemaTooNew:      schemaTooNewWording,
	doctor.ProblemEmbeddingMismatch: embeddingMismatchWording,
	doctor.ProblemReindexPending: fixed("reindexação incompleta: parte dos eventos está sem vetor; rode `cade reindex`",
		"unfinished reindex: some events have no vector; run `cade reindex`"),
	doctor.ProblemMigrationPending: migrationWording,
	doctor.ProblemPlainCopies:      plainCopiesWording,
	doctor.ProblemKeyNotFound:      keyNotFoundWording,
}

func plainCopiesWording(finding doctor.Finding, language Language) string {
	return fmt.Sprintf(language.pick("%s ainda em texto puro, de antes de cifrar; apague com `cade forget --backups`",
		"%s still in plain text, from before it was encrypted; delete them with `cade forget --backups`"),
		language.count(finding.Encryption.PlainCopies, databaseCopyNoun))
}

func keyNotFoundWording(finding doctor.Finding, language Language) string {
	return fmt.Sprintf(language.pick("%s; numa máquina sem a chave, defina %s com a chave de recuperação",
		"%s; on a machine without the key, set %s to the recovery key"), finding.Encryption.KeyError, dbkey.RecoveryKeyVariable)
}

func thresholdModelWording(finding doctor.Finding, language Language) string {
	return thresholdAdvice(finding.Database.ThresholdCalibration.Model, finding.ConfiguredModel, language)
}

// problemText words the finding's problem.
func problemText(finding doctor.Finding, language Language) string {
	wording, known := problemWordings[finding.Problem]
	if !known {
		return fmt.Sprintf("problem %d", finding.Problem)
	}
	return wording(finding, language)
}

func fixed(portuguese, english string) problemWording {
	return func(_ doctor.Finding, language Language) string { return language.pick(portuguese, english) }
}

func withSetting(portuguese, english string) problemWording {
	return func(finding doctor.Finding, language Language) string {
		return fmt.Sprintf(language.pick(portuguese, english), finding.Setting)
	}
}

// The tasks that download the models; the speech and face models have their
// own, since most people never turn audio or faces on.
const (
	modelsTask       = "go tool mage models"
	speechModelsTask = "go tool mage speechModels"
	faceModelsTask   = "go tool mage faceModels"
)

// downloadTasks is what fetches each model file.
var downloadTasks = map[doctor.Subject]string{
	doctor.SubjectEmbeddingModel: modelsTask, doctor.SubjectGenerationModel: modelsTask, doctor.SubjectVisionProjector: modelsTask,
	doctor.SubjectSpeechModel: speechModelsTask, doctor.SubjectSpeechProjector: speechModelsTask,
	doctor.SubjectFaceDetector: faceModelsTask, doctor.SubjectFaceRecognizer: faceModelsTask,
}

func missingWording(finding doctor.Finding, language Language) string {
	if task, downloaded := downloadTasks[finding.Subject]; downloaded {
		return fmt.Sprintf(language.pick("não existe; rode `%s` ou ajuste `%s`", "does not exist; run `%s` or set `%s`"), task, finding.Setting)
	}
	return fmt.Sprintf(language.pick("não existe; corrija ou remova de `%s`", "does not exist; fix it or remove it from `%s`"), finding.Setting)
}

func schemaTooNewWording(finding doctor.Finding, language Language) string {
	return fmt.Sprintf(language.pick("esquema v%d, mais novo que este cade (v%d); atualize o cade", "schema v%d, newer than this cade (v%d); update cade"),
		finding.Database.SchemaVersion, finding.Database.LatestSchemaVersion)
}

func visionModelMismatchWording(finding doctor.Finding, language Language) string {
	return fmt.Sprintf(language.pick(
		"feito para um modelo de dimensão %d, mas o de geração, %q, tem %d; use o mmproj lançado junto com ele",
		"made for a model of dimension %d, but the generation one, %q, has %d; use the mmproj released with it"),
		finding.ProjectorLength, path.Base(finding.PairedModelPath), finding.PairedModelLength)
}

func embeddingMismatchWording(finding doctor.Finding, language Language) string {
	return fmt.Sprintf(language.pick("vetores de %s, mas a configuração usa %s; rode `cade reindex`", "vectors from %s, but the config uses %s; run `cade reindex`"),
		finding.Database.EmbeddingModel, finding.ConfiguredModel)
}

// migrationWording warns of the copy: a real history needed ~1 minute and
// as much free disk as the database.
func migrationWording(finding doctor.Finding, language Language) string {
	database := finding.Database
	text := fmt.Sprintf(language.pick("esquema v%d; o próximo comando migra para v%d", "schema v%d; the next command migrates it to v%d"),
		database.SchemaVersion, database.LatestSchemaVersion)
	if !database.MigrationBackup {
		return text
	}
	return text + fmt.Sprintf(language.pick(", antes gravando uma cópia (~%d MB)", ", first writing a copy (~%d MB)"), megabytesOf(database.SizeBytes))
}

func emptyVectorSlotsWording(finding doctor.Finding, language Language) string {
	return fmt.Sprintf(language.pick("%.0f%% das posições de vetores podem ser liberadas; rode `cade compact`", "%.0f%% of the vector positions can be freed; run `cade compact`"),
		emptyPercent(finding.Database.VectorSlots.ReclaimableShare()))
}
