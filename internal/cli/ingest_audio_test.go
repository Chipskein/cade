package cli

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/syntheticaudio"
	"github.com/chipskein/cade/internal/testfakes"
)

const (
	meetingPath = "/home/ana/audios/reuniao.wav"
	brokenPath  = "/home/ana/audios/quebrado.mp3"
)

// spokenWAV is a different file for each number of seconds.
func spokenWAV(seconds int) []byte {
	return syntheticaudio.WAV(syntheticaudio.Speech(llm.AudioSampleRate, seconds*llm.AudioSampleRate), 1, llm.AudioSampleRate)
}

func audioWorld(audioOn bool) *fakeWorld {
	world := newFakeWorld()
	world.realFiles = true
	world.cfg.Sources.Audio = audioOn
	world.cfg.Sources.Directories = []string{"/home/ana/audios"}
	world.transcriber = &testfakes.FakeTranscriber{Replies: []string{"language Portuguese<asr_text>O deploy ficou para sexta."}}
	addFile(world, meetingPath, spokenWAV(2))
	addFile(world, brokenPath, []byte("isto não é um áudio"))
	return world
}

func TestIngestTranscribesAudiosWhenOn(t *testing.T) {
	world := audioWorld(true)
	code, stdout, stderr := world.run("ingest", "file")
	if code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	heard := storedFile(t, world, meetingPath)
	if heard.Content != "reuniao.wav\nÁudio: O deploy ficou para sexta." || heard.Audio().Status != event.AudioTranscribed || heard.Audio().Duration != 2*time.Second {
		t.Errorf("content = %q, %+v", heard.Content, heard.Audio())
	}
	if broken := storedFile(t, world, brokenPath); broken.Audio().Status != event.AudioUnreadable || broken.Content != "quebrado.mp3" {
		t.Errorf("corrupt file = %q, %+v", broken.Content, broken.Audio())
	}
	if !strings.Contains(stdout, "1 transcrito, 0 reaproveitados, 0 para depois, 1 ilegível") {
		t.Errorf("report = %q", stdout)
	}
	if !world.transcriber.Closed || world.transcriberOpenAtEmbedderLoad {
		t.Error("expected the speech model freed before the embedder loads")
	}
}

func TestIngestLeavesAudiosByNameWhenOff(t *testing.T) {
	world := audioWorld(false)
	if code, _, stderr := world.run("ingest", "file"); code != 0 {
		t.Fatalf("code %d: %s", code, stderr)
	}
	if off := storedFile(t, world, meetingPath); off.Content != "reuniao.wav" || off.Audio().Status != event.AudioNone || world.transcriberLoads != 0 {
		t.Errorf("content = %q, %+v, %d loads", off.Content, off.Audio(), world.transcriberLoads)
	}
}

func TestTheNextRunTranscribesWhatWaitedAndNothingElse(t *testing.T) {
	world := audioWorld(true)
	world.cfg.Ingest.MaxAudiosPerRun = 1
	addFile(world, "/home/ana/audios/aula.wav", spokenWAV(3))
	if _, stdout, _ := world.run("ingest", "file"); !strings.Contains(stdout, "1 transcrito, 0 reaproveitados, 1 para depois") || !strings.Contains(stdout, "próximas execuções") {
		t.Errorf("first run = %q", stdout)
	}
	world.run("ingest", "file")
	if waited := storedFile(t, world, meetingPath); waited.Audio().Status != event.AudioTranscribed || world.transcriberLoads != 2 {
		t.Errorf("after the second run = %+v, %d loads", waited.Audio(), world.transcriberLoads)
	}
	if _, stdout, _ := world.run("ingest", "file"); world.transcriberLoads != 2 || strings.Contains(stdout, "áudios") {
		t.Errorf("third run loaded the model again (%d): %q", world.transcriberLoads, stdout)
	}
}

func TestASpeechModelFailureStopsTheIngest(t *testing.T) {
	world := audioWorld(true)
	world.transcriber.FailWith = errors.New("out of memory")
	if code, _, stderr := world.run("ingest", "file"); code == 0 || !strings.Contains(stderr, "out of memory") || world.embedderLoads != 0 {
		t.Errorf("code %d, stderr %q, %d embedder loads", code, stderr, world.embedderLoads)
	}
}

func TestAudioReportInEnglish(t *testing.T) {
	world := audioWorld(true)
	world.cfg.UI.Language = "en"
	if _, stdout, _ := world.run("ingest", "file"); !strings.Contains(stdout, "1 transcribed, 0 reused, 0 left for later, 1 unreadable") {
		t.Errorf("report = %q", stdout)
	}
}

func TestAudioProgressLine(t *testing.T) {
	line := audioProgressLine(3, 20, 750*time.Second, 40*time.Minute, Portuguese)
	if line != "Transcrevendo áudios: 3/20 (15%) · 12:30 de 40:00" {
		t.Errorf("line = %q", line)
	}
}

func TestAudioPaceEstimatesTheCurrentAudio(t *testing.T) {
	now := cliNow
	pace := audioPace{now: func() time.Time { return now }}
	pace.advance(30 * time.Second)
	if got := pace.suffix(5 * time.Minute); got != "" {
		t.Errorf("after one part = %q, want no estimate yet", got)
	}
	now = now.Add(10 * time.Second)
	pace.advance(time.Minute)
	if got := pace.suffix(5 * time.Minute); got != " · ETA ~1m20s" {
		t.Errorf("10 s for 30 s of audio, 4 min left = %q", got)
	}
	pace.advance(20 * time.Second)
	if got := pace.suffix(time.Minute); got != "" {
		t.Errorf("another audio = %q, want no estimate yet", got)
	}
}
