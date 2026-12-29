package cli

import (
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/transcription"
)

// retranscribeWorld has audios on disk stored with a transcript by an older
// model, one per path.
func retranscribeWorld(paths ...string) *fakeWorld {
	world := newFakeWorld()
	world.transcriber = &testfakes.FakeTranscriber{Replies: []string{"language Portuguese<asr_text>Fala nova."}}
	for i, path := range paths {
		raw := spokenWAV(i + 1)
		addFile(world, path, raw)
		old := event.Audio{SHA256: transcription.Hash(raw), Status: event.AudioTranscribed, Model: "old.gguf", Revision: 1, Transcript: "antiga"}
		metadata := event.File{Path: path, ModifiedAt: cliNow}.Metadata()
		for key, value := range old.Metadata() {
			metadata[key] = value
		}
		world.store.Events = append(world.store.Events, event.Event{UID: event.StableID(event.SourceFile, path), Source: event.SourceFile,
			Timestamp: cliNow, Content: "a.wav\n" + old.SearchableText(), Metadata: metadata})
	}
	return world
}

func TestReindexTranscriptsWorksInBatches(t *testing.T) {
	world := retranscribeWorld("/home/ana/audios/a.wav", "/home/ana/audios/b.wav", "/home/ana/audios/c.wav")
	world.cfg.Ingest.MaxAudiosPerRun = 2
	code, stdout, stderr := world.run("reindex", "--transcripts")
	if code != 0 || !strings.Contains(stdout, "3 áudios transcritos de novo com "+world.cfg.Audio.ModelName()+".") {
		t.Fatalf("expected three audios transcribed again, got %d %q %q", code, stdout, stderr)
	}
	stored := world.store.Events[0]
	if stored.Audio().Model != world.cfg.Audio.ModelName() || stored.Content != "a.wav\nÁudio: Fala nova." {
		t.Errorf("stored = %+v", stored)
	}
	if world.transcriberLoads != 2 || world.embedderLoads != 2 || world.transcriberOpenAtEmbedderLoad {
		t.Errorf("speech loads = %d, embedder loads = %d, together = %v", world.transcriberLoads, world.embedderLoads, world.transcriberOpenAtEmbedderLoad)
	}
}

func TestReindexTranscriptsSkipsAChangedFile(t *testing.T) {
	world := retranscribeWorld("/home/ana/audios/a.wav")
	addFile(world, "/home/ana/audios/a.wav", spokenWAV(5))
	if _, stdout, _ := world.run("reindex", "--transcripts"); !strings.Contains(stdout, "0 áudios transcritos de novo") || !strings.Contains(stdout, "1 pulado") || world.embedderLoads != 0 {
		t.Errorf("stdout = %q, %d embedder loads", stdout, world.embedderLoads)
	}
}

func TestReindexTranscriptsWithNothingOutdatedLoadsNoModel(t *testing.T) {
	world := newFakeWorld()
	if code, stdout, _ := world.run("reindex", "--transcripts", "--captions"); code != 0 || world.transcriberLoads+world.describerLoads+world.embedderLoads != 0 || !strings.Contains(stdout, "0 áudios") || !strings.Contains(stdout, "0 imagens") {
		t.Errorf("code %d, stdout %q", code, stdout)
	}
}
