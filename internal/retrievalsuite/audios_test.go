package retrievalsuite

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/llm/llamacpp"
	"github.com/chipskein/cade/internal/transcription"
)

const (
	audioFixtures       = "../../testdata/audio"
	shippedTranscripts  = "../../testdata/queries/transcripts.json"
	audioModelEnv       = "CADE_TEST_AUDIO_MODEL"
	audioProjectorEnv   = "CADE_TEST_AUDIO_PROJECTOR"
	writeTranscriptsEnv = "CADE_WRITE_TRANSCRIPTS"
	fixtureLimit        = 2 * time.Minute
	// maxDriftPercent is how much of a transcript may differ from the stored
	// one: the CPU and the GPU round differently.
	maxDriftPercent = 5
)

func loadShippedTranscripts(t *testing.T) Transcripts {
	t.Helper()
	file, err := os.Open(shippedTranscripts)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	transcripts, err := LoadTranscripts(file)
	if err != nil {
		t.Fatal(err)
	}
	return transcripts
}

func audioEventOf(fixture string) CorpusEvent {
	return CorpusEvent{ID: "a", Source: event.SourceFile, Audio: fixture, Metadata: event.File{Path: "/home/eu/audios/" + fixture}.Metadata()}
}

func TestFillAudiosPlacesTheTranscript(t *testing.T) {
	corpus := Corpus{Events: []CorpusEvent{audioEventOf("a.mp3"), {ID: "commit", Source: event.SourceGit, Content: "fix"}}}
	transcripts := Transcripts{"a.mp3": {Model: "asr", Revision: 1, Parts: []TranscriptPart{{0, "bom dia"}, {28000, "até sexta"}}}}
	if err := corpus.FillAudios(transcripts); err != nil {
		t.Fatal(err)
	}
	filled := corpus.Events[0]
	audio := (event.Event{Metadata: filled.Metadata}).Audio()
	if filled.Content != "a.mp3\nÁudio: bom dia\faté sexta" || len(audio.PartStarts) != 2 || audio.PartStarts[1] != 28*time.Second {
		t.Errorf("content = %q, audio = %+v", filled.Content, audio)
	}
	if corpus.Events[1].Content != "fix" {
		t.Errorf("the other event changed: %+v", corpus.Events[1])
	}
}

func TestFillAudiosRejectsWhatItCannotPlace(t *testing.T) {
	onGit := audioEventOf("a.mp3")
	onGit.Source = event.SourceGit
	for name, corpusEvent := range map[string]CorpusEvent{"no transcript": audioEventOf("outro.mp3"), "not a file": onGit} {
		corpus := Corpus{Events: []CorpusEvent{corpusEvent}}
		if err := corpus.FillAudios(Transcripts{"a.mp3": {}}); err == nil || !strings.Contains(err.Error(), corpusEvent.Audio) {
			t.Errorf("%s: error = %v, want it to name %q", name, err, corpusEvent.Audio)
		}
	}
}

func TestLoadTranscriptsRejectsAnotherShape(t *testing.T) {
	if _, err := LoadTranscripts(strings.NewReader(`["a.mp3"]`)); err == nil {
		t.Error("expected a list to be rejected")
	}
}

// Every fixture decodes, in each of the formats, and has its transcript.
func TestShippedAudiosDecode(t *testing.T) {
	transcripts := loadShippedTranscripts(t)
	for name, transcript := range transcripts {
		listener := fixtureListener(nil)
		audio, err := listener.Inspect(context.Background(), name, readAudioFixture(t, name))
		if err != nil || audio.Status != event.AudioPending || audio.Duration < 3*time.Second {
			t.Errorf("%s = %+v (err %v), expected a few seconds of audio", name, audio, err)
		}
		if last := transcript.Parts[len(transcript.Parts)-1]; time.Duration(last.StartMS)*time.Millisecond >= audio.Duration {
			t.Errorf("%s: a part starts at %d ms, after its end at %v", name, last.StartMS, audio.Duration)
		}
	}
	if len(transcripts) != 4 {
		t.Errorf("expected one transcript for each of the 4 formats, got %d", len(transcripts))
	}
}

func readAudioFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(audioFixtures, name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func fixtureListener(load transcription.Loader) *transcription.Listener {
	return transcription.NewListener(audiofile.DecoderReader{}, load, config.Defaults().Audio.ModelName(), fixtureLimit, slog.New(slog.DiscardHandler))
}

// TestShippedTranscriptsWithModel compares the stored transcripts with what
// the model hears now; CADE_WRITE_TRANSCRIPTS=1 stores the new ones.
func TestShippedTranscriptsWithModel(t *testing.T) {
	model, projector := os.Getenv(audioModelEnv), os.Getenv(audioProjectorEnv)
	if model == "" || projector == "" {
		t.Skipf("%s or %s not set; skipping the speech model", audioModelEnv, audioProjectorEnv)
	}
	listener := fixtureListener(func() (transcription.ClosableTranscriber, error) {
		settings := config.Defaults().Audio
		return llamacpp.LoadAudioTranscriber(llamacpp.ModelOptions{Path: model, ContextTokens: settings.ContextTokens, GPULayers: settings.GPULayers}, projector)
	})
	defer listener.Close()
	heard := Transcripts{}
	for name, stored := range loadShippedTranscripts(t) {
		heard[name] = hearFixture(t, listener, name)
		wrong, words := transcription.WordErrors(stored.audio().Transcript, heard[name].audio().Transcript)
		if wrong*100 > words*maxDriftPercent && os.Getenv(writeTranscriptsEnv) == "" {
			t.Errorf("%s: %d of %d words differ\n stored %+v\n heard  %+v", name, wrong, words, stored, heard[name])
		}
	}
	if os.Getenv(writeTranscriptsEnv) != "" {
		writeTranscripts(t, heard)
	}
}

func hearFixture(t *testing.T, listener *transcription.Listener, name string) Transcript {
	t.Helper()
	audio, err := listener.Listen(context.Background(), name, readAudioFixture(t, name), event.Audio{})
	if err != nil || audio.Status != event.AudioTranscribed {
		t.Fatalf("%s: %+v (err %v)", name, audio, err)
	}
	transcript := Transcript{Model: audio.Model, Revision: audio.Revision}
	for index, text := range strings.Split(audio.Transcript, event.TranscriptSeparator) {
		transcript.Parts = append(transcript.Parts, TranscriptPart{StartMS: audio.PartStarts[index].Milliseconds(), Text: text})
	}
	return transcript
}

func writeTranscripts(t *testing.T, transcripts Transcripts) {
	t.Helper()
	writeFixtureJSON(t, shippedTranscripts, transcripts)
}

func writeFixtureJSON(t *testing.T, path string, fixture any) {
	t.Helper()
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(fixture); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}
