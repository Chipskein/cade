package cli

import (
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/event"
)

// watchedVideoWorld has a video read by the models of the config.
func watchedVideoWorld(t *testing.T) *fakeWorld {
	t.Helper()
	world := videoWorld()
	if code, _, stderr := world.run("ingest", "file"); code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	return world
}

func TestReindexCaptionsDescribesVideosAgain(t *testing.T) {
	world := watchedVideoWorld(t)
	world.cfg.Generation.ModelPath = "/models/novo.gguf"
	world.describer.Reply = "Uma planilha."
	code, stdout, stderr := world.run("reindex", "--captions")
	if code != 0 || !strings.Contains(stdout, "1 vídeo descrito de novo com novo.gguf.") {
		t.Fatalf("code %d, %q, %q", code, stdout, stderr)
	}
	want := "reuniao.mp4\nImagem: Uma planilha.\fÁudio: O deploy ficou para sexta.\fImagem: Uma planilha."
	if again := storedFile(t, world, recordingPath); again.Content != want || world.describerOpenAtEmbedderLoad {
		t.Errorf("content = %q", again.Content)
	}
}

func TestReindexTranscriptsTranscribesVideosAgain(t *testing.T) {
	world := watchedVideoWorld(t)
	world.cfg.Audio.ModelPath = "/models/fala-nova.gguf"
	world.transcriber.Replies = []string{"language Portuguese<asr_text>Fala nova."}
	code, stdout, stderr := world.run("reindex", "--transcripts")
	if code != 0 || !strings.Contains(stdout, "0 áudios transcritos de novo") || !strings.Contains(stdout, "1 vídeo transcrito de novo com fala-nova.gguf.") {
		t.Fatalf("code %d, %q, %q", code, stdout, stderr)
	}
	if again := storedFile(t, world, recordingPath); !strings.Contains(again.Content, "Áudio: Fala nova.") || len(again.Video().Frames) != 2 {
		t.Errorf("content = %q", again.Content)
	}
}

func TestReindexSkipsAChangedVideo(t *testing.T) {
	world := watchedVideoWorld(t)
	world.cfg.Generation.ModelPath = "/models/novo.gguf"
	addFile(world, recordingPath, []byte("\x00outra gravação"))
	if _, stdout, _ := world.run("reindex", "--captions"); !strings.Contains(stdout, "0 vídeos descritos de novo") || !strings.Contains(stdout, "1 pulado") {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestReindexSaysNothingOfVideosWithoutAny(t *testing.T) {
	if _, stdout, _ := newFakeWorld().run("reindex", "--captions", "--transcripts"); strings.Contains(stdout, "vídeo") {
		t.Errorf("stdout = %q", stdout)
	}
}

func TestSplitVideosKeepsTheOrder(t *testing.T) {
	video := event.Event{UID: "v", Metadata: event.Video{Status: event.VideoRead}.Metadata()}
	videos, others := splitVideos([]event.Event{{UID: "a"}, video, {UID: "b"}})
	if len(videos) != 1 || videos[0].UID != "v" || len(others) != 2 || others[1].UID != "b" {
		t.Errorf("videos = %+v, others = %+v", videos, others)
	}
}
