package transcription

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/llm/llamacpp"
)

// The error rate is measured on FLEURS (CC-BY-4.0), which is too large for the
// repository: CADE_FLEURS_DIR holds, for each language, its test.tsv and the
// clips of its test.tar.gz in clips/ (docs/BENCHMARKS.md says how).
const (
	audioModelEnv     = "CADE_TEST_AUDIO_MODEL"
	audioProjectorEnv = "CADE_TEST_AUDIO_PROJECTOR"
	fleursDirEnv      = "CADE_FLEURS_DIR"
	fleursClipsEnv    = "CADE_FLEURS_CLIPS"
	defaultClips      = 100
	// Columns of test.tsv: the file and its sentence without punctuation.
	fleursFileColumn = 1
	fleursTextColumn = 3
)

type fleursClip struct{ path, sentence string }

// fleursClips lists the first count sentences of a language, one recording of
// each.
func fleursClips(t *testing.T, directory string, count int) []fleursClip {
	t.Helper()
	table, err := os.ReadFile(filepath.Join(directory, "test.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var clips []fleursClip
	seen := map[string]bool{}
	for line := range strings.Lines(string(table)) {
		columns := strings.Split(line, "\t")
		path := filepath.Join(directory, "clips", columns[fleursFileColumn])
		if _, err := os.Stat(path); err != nil || seen[columns[fleursTextColumn]] {
			continue
		}
		seen[columns[fleursTextColumn]] = true
		clips = append(clips, fleursClip{path: path, sentence: columns[fleursTextColumn]})
	}
	return clips[:min(count, len(clips))]
}

func requiredEnv(t *testing.T, variable string) string {
	t.Helper()
	value := os.Getenv(variable)
	if value == "" {
		t.Skipf("%s not set; skipping the error rate of the speech model", variable)
	}
	return value
}

func TestErrorRateOnFLEURS(t *testing.T) {
	directory := requiredEnv(t, fleursDirEnv)
	transcriber, err := llamacpp.LoadAudioTranscriber(llamacpp.ModelOptions{Path: requiredEnv(t, audioModelEnv),
		ContextTokens: ContextTokens, GPULayers: -1}, requiredEnv(t, audioProjectorEnv))
	if err != nil {
		t.Fatal(err)
	}
	defer transcriber.Close()
	count := defaultClips
	if asked, err := strconv.Atoi(os.Getenv(fleursClipsEnv)); err == nil {
		count = asked
	}
	for _, language := range []string{"pt_br", "en_us"} {
		t.Run(language, func(t *testing.T) {
			measureErrorRate(t, transcriber, fleursClips(t, filepath.Join(directory, language), count))
		})
	}
}

func measureErrorRate(t *testing.T, transcriber *llamacpp.AudioTranscriber, clips []fleursClip) {
	var errorCount, wordCount int
	var listened, spent time.Duration
	for _, clip := range clips {
		heard, length, took := transcribeClip(t, transcriber, clip.path)
		clipErrors, words := WordErrors(clip.sentence, heard)
		if clipErrors > 0 {
			t.Logf("%d/%d\n  said  %s\n  heard %s", clipErrors, words, clip.sentence, heard)
		}
		errorCount, wordCount = errorCount+clipErrors, wordCount+words
		listened, spent = listened+length, spent+took
	}
	t.Logf("WER %.1f%% (%d of %d words), %d clips, %.1f min of audio, %.2f s per minute of audio",
		100*float64(errorCount)/float64(wordCount), errorCount, wordCount, len(clips), listened.Minutes(), spent.Seconds()/listened.Minutes())
}

func transcribeClip(t *testing.T, transcriber *llamacpp.AudioTranscriber, path string) (heard string, length, took time.Duration) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := audiofile.DecoderReader{}.Open(raw)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	started := time.Now()
	parts, err := Transcribe(context.Background(), stream, transcriber, func(done time.Duration) { length = done })
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, part := range parts {
		texts = append(texts, part.Text)
	}
	return strings.Join(texts, " "), length, time.Since(started)
}
