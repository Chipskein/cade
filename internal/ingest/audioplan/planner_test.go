package audioplan

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/syntheticaudio"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/transcription"
)

const (
	planRoot   = "/audios"
	spokenFile = "fala"
)

var planTime = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

type planWorld struct {
	store   *testfakes.FakeEventStore
	reader  *testfakes.FakeAudioReader
	model   *testfakes.FakeTranscriber
	planner *Planner
	loads   int
}

func newPlanWorld() *planWorld {
	speech := func() audiofile.Stream {
		return &testfakes.FakeAudioStream{Samples: syntheticaudio.Tone(440, llm.AudioSampleRate, llm.AudioSampleRate)}
	}
	world := &planWorld{
		store:  testfakes.NewFakeEventStore(),
		reader: &testfakes.FakeAudioReader{Streams: map[string]func() audiofile.Stream{spokenFile: speech, "outra": speech}},
		model:  &testfakes.FakeTranscriber{Replies: []string{"o deploy ficou para sexta", "outra fala"}},
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	load := func() (transcription.ClosableTranscriber, error) { world.loads++; return world.model, nil }
	listener := transcription.NewListener(world.reader, load, "asr.gguf", time.Minute, logger)
	world.planner = NewPlanner(world.store, listener, Settings{MaxBytes: 100, MaxPerRun: 1}, logger)
	return world
}

func (w *planWorld) plan(t *testing.T, files fstest.MapFS) {
	t.Helper()
	opts := filesource.Options{IgnoredDirNames: []string{"node_modules"}}
	if err := w.planner.PlanDirectory(context.Background(), files, planRoot, opts); err != nil {
		t.Fatalf("plan: %v", err)
	}
}

func audioFile(raw string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(raw), ModTime: planTime}
}

func TestPlanTranscribesUpToTheLimit(t *testing.T) {
	world := newPlanWorld()
	world.plan(t, fstest.MapFS{"a.MP3": audioFile(spokenFile), "b.wav": audioFile("outra"), "notas.md": audioFile("x"), "node_modules/c.wav": audioFile("outra")})
	readings := world.planner.Readings()
	if got := readings[planRoot+"/a.MP3"]; got.Status != event.AudioTranscribed || got.Transcript != "o deploy ficou para sexta" {
		t.Errorf("first audio = %+v", got)
	}
	if got := readings[planRoot+"/b.wav"]; got.Status != event.AudioPending || got.SHA256 == "" {
		t.Errorf("second audio = %+v", got)
	}
	if tally := world.planner.Tally(); tally != (Tally{Transcribed: 1, Pending: 1}) || tally.Done() != 2 || len(readings) != 2 {
		t.Errorf("tally = %+v, readings = %+v", tally, readings)
	}
}

func TestUnreadableFilesNeverStopThePlan(t *testing.T) {
	world := newPlanWorld()
	world.plan(t, fstest.MapFS{"a.wav": {Data: make([]byte, 101), ModTime: planTime}, "b.wav": audioFile("isto não é áudio"), "c.wav": audioFile(spokenFile)})
	if tally := world.planner.Tally(); tally != (Tally{Transcribed: 1, Unreadable: 2}) {
		t.Errorf("tally = %+v", tally)
	}
}

func TestACopyReusesTheTranscript(t *testing.T) {
	world := newPlanWorld()
	stored := event.Audio{SHA256: transcription.Hash([]byte(spokenFile)), Status: event.AudioTranscribed, Transcript: "já transcrito"}
	world.store.Events = append(world.store.Events, event.Event{UID: "x", Metadata: stored.Metadata()})
	world.plan(t, fstest.MapFS{"copia.wav": audioFile(spokenFile)})
	if got := world.planner.Readings()[planRoot+"/copia.wav"]; got.Transcript != "já transcrito" || world.loads != 0 || world.planner.Tally().Reused != 1 {
		t.Errorf("reading = %+v, loads = %d, tally = %+v", got, world.loads, world.planner.Tally())
	}
}

func storedAudio(modified time.Time, status event.AudioStatus) event.Event {
	path := planRoot + "/a.wav"
	metadata := event.File{Path: path, ModifiedAt: modified}.Metadata()
	maps.Copy(metadata, event.Audio{SHA256: "antigo", Status: status}.Metadata())
	return event.Event{UID: event.StableID(event.SourceFile, path), Source: event.SourceFile, Metadata: metadata}
}

func TestSettledFilesAreNotReadAgain(t *testing.T) {
	cases := map[string]struct {
		modified time.Time
		status   event.AudioStatus
		reads    int
	}{
		"transcribed":         {planTime, event.AudioTranscribed, 0},
		"unreadable":          {planTime, event.AudioUnreadable, 0},
		"pending":             {planTime, event.AudioPending, 1},
		"stored by name only": {planTime, event.AudioNone, 1},
		"file changed":        {planTime.Add(-time.Hour), event.AudioTranscribed, 1},
	}
	for name, test := range cases {
		world := newPlanWorld()
		world.store.Events = append(world.store.Events, storedAudio(test.modified, test.status))
		files := fstest.MapFS{"a.wav": audioFile(spokenFile)}
		if count, err := world.planner.CountUnsettled(context.Background(), files, planRoot, filesource.Options{}); err != nil || count != test.reads || world.reader.Opened != 0 {
			t.Errorf("%s: counted %d after opening %d (err %v), want %d", name, count, world.reader.Opened, err, test.reads)
		}
		world.plan(t, files)
		if len(world.planner.Readings()) != test.reads {
			t.Errorf("%s: readings = %+v, want %d", name, world.planner.Readings(), test.reads)
		}
	}
}

func TestAForgottenAudioIsNotHeard(t *testing.T) {
	world := newPlanWorld()
	world.store.Forgotten = map[string]bool{event.StableID(event.SourceFile, planRoot+"/a.wav"): true}
	world.plan(t, fstest.MapFS{"a.wav": audioFile(spokenFile)})
	if world.reader.Opened != 0 || len(world.planner.Readings()) != 0 {
		t.Errorf("opened %d, readings = %+v", world.reader.Opened, world.planner.Readings())
	}
}

func TestFailuresOfTheModelOrTheStoreStopThePlan(t *testing.T) {
	failure := errors.New("out of memory")
	breakings := map[string]func(*planWorld){
		"model": func(w *planWorld) { w.model.FailWith = failure },
		"store": func(w *planWorld) { w.store.FailWith = failure },
	}
	for name, breakWorld := range breakings {
		world := newPlanWorld()
		breakWorld(world)
		err := world.planner.PlanDirectory(context.Background(), fstest.MapFS{"a.wav": audioFile(spokenFile)}, planRoot, filesource.Options{})
		if !errors.Is(err, failure) || len(world.planner.Readings()) != 0 {
			t.Errorf("%s: error = %v, readings = %+v", name, err, world.planner.Readings())
		}
	}
}

func TestACancelledRunMarksNothing(t *testing.T) {
	world := newPlanWorld()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := world.planner.listen(ctx, "a.wav", []byte(spokenFile)); !errors.Is(err, context.Canceled) || world.planner.Tally() != (Tally{}) {
		t.Errorf("error = %v, tally = %+v", err, world.planner.Tally())
	}
}
