package cli

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/syntheticaudio"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/videofile"
)

const (
	recordingPath   = "/home/ana/videos/reuniao.mp4"
	brokenVideoPath = "/home/ana/videos/quebrado.mkv"
	recordingBytes  = "\x00uma reunião gravada"
)

func plainFrame(at time.Duration, shade uint8) videofile.Frame {
	picture := image.NewRGBA(image.Rect(0, 0, 64, 36))
	draw.Draw(picture, picture.Bounds(), image.NewUniform(color.Gray{Y: shade}), image.Point{}, draw.Src)
	return videofile.Frame{At: at, Image: picture}
}

func videoWorld() *fakeWorld {
	world := newFakeWorld()
	world.realFiles = true
	world.cfg.Sources.Video, world.cfg.Sources.Images, world.cfg.Sources.Audio = true, true, true
	world.cfg.Sources.Directories = []string{"/home/ana/videos"}
	world.describer = &testfakes.FakeImageDescriber{Reply: "Um gráfico de vendas."}
	world.transcriber = &testfakes.FakeTranscriber{Replies: []string{"language Portuguese<asr_text>O deploy ficou para sexta."}}
	sound := func() audiofile.Stream {
		return &testfakes.FakeAudioStream{Samples: syntheticaudio.Speech(llm.AudioSampleRate, 2*llm.AudioSampleRate)}
	}
	shots := []videofile.Frame{plainFrame(0, 0), plainFrame(40*time.Second, 255)}
	world.videoReader = &testfakes.FakeVideoReader{Videos: map[string]*testfakes.FakeVideo{recordingBytes: {Length: time.Minute, Shots: shots, Sound: sound}}}
	addFile(world, recordingPath, []byte(recordingBytes))
	addFile(world, brokenVideoPath, []byte("isto não é um vídeo"))
	return world
}

func TestIngestReadsVideosWithBothModels(t *testing.T) {
	world := videoWorld()
	code, stdout, stderr := world.run("ingest", "file")
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	want := "reuniao.mp4\nImagem: Um gráfico de vendas.\fÁudio: O deploy ficou para sexta.\fImagem: Um gráfico de vendas."
	if watched := storedFile(t, world, recordingPath); watched.Content != want || len(watched.Video().Frames) != 2 || watched.Audio().Status != event.AudioTranscribed {
		t.Errorf("content = %q, %+v", watched.Content, watched.Video())
	}
	if broken := storedFile(t, world, brokenVideoPath); broken.Video().Status != event.VideoUnreadable || broken.Content != "quebrado.mkv" {
		t.Errorf("corrupt file = %q, %+v", broken.Content, broken.Video())
	}
	if !strings.Contains(stdout, "1 lido, 0 reaproveitados, 0 para depois, 1 ilegível") {
		t.Errorf("report = %q", stdout)
	}
	if !strings.Contains(stderr, "Descrevendo vídeos: 1/2 (50%) · quadro 2 de 2") || !strings.Contains(stderr, "Transcrevendo vídeos: ") {
		t.Errorf("progress = %q", stderr)
	}
	if !world.describer.Closed || !world.transcriber.Closed || world.transcriberOpenAtEmbedderLoad {
		t.Error("expected both models freed before the embedder loads")
	}
}

func TestIngestLeavesVideosByNameWhenOff(t *testing.T) {
	world := videoWorld()
	world.cfg.Sources.Video = false
	if code, _, stderr := world.run("ingest", "file"); code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if off := storedFile(t, world, recordingPath); off.Content != "reuniao.mp4" || off.Video().Status != event.VideoNone || world.videoReader.Opened != 0 {
		t.Errorf("content = %q, opened %d", off.Content, world.videoReader.Opened)
	}
}

func TestTurningAudioOnLaterCompletesTheVideo(t *testing.T) {
	world := videoWorld()
	world.cfg.Sources.Audio = false
	world.run("ingest", "file")
	if first := storedFile(t, world, recordingPath); strings.Contains(first.Content, "Áudio") || len(first.Video().Frames) != 2 {
		t.Fatalf("with images only = %q", first.Content)
	}
	world.cfg.Sources.Audio = true
	world.run("ingest", "file")
	second := storedFile(t, world, recordingPath)
	if !strings.Contains(second.Content, "O deploy ficou para sexta") || len(second.Video().Frames) != 2 || world.describerLoads != 1 {
		t.Errorf("after audio = %q, %d loads of the vision model", second.Content, world.describerLoads)
	}
	opened := world.videoReader.Opened
	if _, stdout, _ := world.run("ingest", "file"); world.videoReader.Opened != opened || strings.Contains(stdout, "vídeos") {
		t.Errorf("a third run opened the video again: %q", stdout)
	}
}

func TestVideosPastTheLimitWait(t *testing.T) {
	world := videoWorld()
	world.cfg.Ingest.MaxVideosPerRun = 1
	world.cfg.UI.Language = "en"
	world.videoReader.Videos["aula"] = &testfakes.FakeVideo{Length: time.Minute, Shots: []videofile.Frame{plainFrame(0, 0)}}
	addFile(world, "/home/ana/videos/aula.mp4", []byte("aula"))
	if _, stdout, _ := world.run("ingest", "file"); !strings.Contains(stdout, "1 read, 0 reused, 2 left for later, 0 unreadable") || !strings.Contains(stdout, "next runs") {
		t.Errorf("report = %q", stdout)
	}
}

func TestAModelFailureOnAVideoStopsTheIngest(t *testing.T) {
	world := videoWorld()
	world.describer.FailWith = errors.New("out of memory")
	if code, _, stderr := world.run("ingest", "file"); code == 0 || !strings.Contains(stderr, "out of memory") || world.embedderLoads != 0 {
		t.Errorf("code %d, stderr %q, %d embedder loads", code, stderr, world.embedderLoads)
	}
}
