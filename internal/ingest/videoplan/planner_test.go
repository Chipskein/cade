package videoplan

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"io"
	"log/slog"
	"maps"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/framesample"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/videofile"
)

const (
	planRoot     = "/videos"
	meeting      = "reuniao"
	otherMeeting = "outra"
	endless      = "sem fim"
	noPictures   = "sem quadros"
)

var planTime = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

type planWorld struct {
	store     *testfakes.FakeEventStore
	reader    *testfakes.FakeVideoReader
	vision    *testfakes.FakeImageDescriber
	describer *imagecaption.FrameDescriber
	planner   *Planner
	loads     int
}

func screenAt(at time.Duration, brightness uint8) videofile.Frame {
	picture := image.NewRGBA(image.Rect(0, 0, 64, 36))
	draw.Draw(picture, picture.Bounds(), image.NewUniform(color.Gray{Y: brightness}), image.Point{}, draw.Src)
	return videofile.Frame{At: at, Image: picture}
}

// threeScreens goes back to the first screen at the end.
func threeScreens() []videofile.Frame {
	return []videofile.Frame{screenAt(0, 0), screenAt(10*time.Second, 0), screenAt(20*time.Second, 255), screenAt(40*time.Second, 0)}
}

func newPlanWorld() *planWorld {
	video := func() *testfakes.FakeVideo {
		return &testfakes.FakeVideo{Length: 2 * time.Minute, Shots: threeScreens()}
	}
	world := &planWorld{
		store: testfakes.NewFakeEventStore(),
		reader: &testfakes.FakeVideoReader{Videos: map[string]*testfakes.FakeVideo{meeting: video(), otherMeeting: video(),
			endless: {Length: time.Hour}, noPictures: {Length: time.Minute, FailWith: videofile.ErrUnsupportedCodec}}},
		vision: &testfakes.FakeImageDescriber{Reply: "Um terminal."},
	}
	load := func() (imagecaption.ClosableDescriber, error) { world.loads++; return world.vision, nil }
	world.describer = imagecaption.NewFrameDescriber(load, "vision.gguf", discardLogger())
	world.planner = NewPlanner(world.store, world.reader, testSettings(), discardLogger())
	return world
}

func testSettings() Settings {
	return Settings{MaxBytes: 100, MaxDuration: 10 * time.Minute, Budget: framesample.Budget{PerMinute: 2, MaxPerVideo: 60}, MaxPerRun: 1}
}

func discardLogger() *slog.Logger { return slog.New(slog.NewJSONHandler(io.Discard, nil)) }

func directoryOf(files fstest.MapFS) Directory {
	return Directory{Files: files, Root: planRoot, Options: filesource.Options{IgnoredDirNames: []string{"node_modules"}}}
}

func videoOf(raw string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(raw), ModTime: planTime}
}

func (w *planWorld) planFrames(t *testing.T, files fstest.MapFS) {
	t.Helper()
	if err := w.planner.Plan(context.Background(), directoryOf(files), w.planner.Frames(w.describer)); err != nil {
		t.Fatalf("plan: %v", err)
	}
}

func (w *planWorld) reading(name string) ingest.VideoReading {
	return w.planner.Readings()[planRoot+"/"+name]
}

func TestPlanDescribesWhatChangesUpToTheLimit(t *testing.T) {
	world := newPlanWorld()
	world.planFrames(t, fstest.MapFS{"a.MP4": videoOf(meeting), "b.mkv": videoOf(otherMeeting), "notas.md": videoOf("x"), "node_modules/c.mp4": videoOf(otherMeeting)})
	first, second := world.reading("a.MP4"), world.reading("b.mkv")
	if first.Video.FramesStatus != event.CaptionDescribed || len(first.Video.Frames) != 3 || first.Video.Frames[1].At != 20*time.Second {
		t.Errorf("first video = %+v", first.Video)
	}
	if first.Text != "Imagem: Um terminal.\fImagem: Um terminal.\fImagem: Um terminal." || len(first.Video.PartStarts) != 3 {
		t.Errorf("text = %q at %v", first.Text, first.Video.PartStarts)
	}
	if len(world.vision.Images) != 2 {
		t.Errorf("the screen that came back was described again: %d calls", len(world.vision.Images))
	}
	if second.Video.FramesStatus != event.CaptionPending || world.reader.Opened != 1 {
		t.Errorf("second video = %+v after opening %d", second.Video, world.reader.Opened)
	}
	if tally := world.planner.Tally(); tally != (Tally{Read: 1, Pending: 1}) || world.planner.Planned() != 2 {
		t.Errorf("tally = %+v after %d videos", tally, world.planner.Planned())
	}
}

func TestUnreadableVideosNeverStopThePlan(t *testing.T) {
	world := newPlanWorld()
	world.planner.settings.MaxPerRun = 10
	world.planFrames(t, fstest.MapFS{"a.mp4": {Data: make([]byte, 101), ModTime: planTime}, "b.mp4": videoOf("isto não é vídeo"),
		"c.mp4": videoOf(endless), "d.mp4": videoOf(noPictures), "e.mp4": videoOf(meeting)})
	for _, name := range []string{"a.mp4", "b.mp4", "c.mp4"} {
		if got := world.reading(name).Video.Status; got != event.VideoUnreadable {
			t.Errorf("%s: status = %q", name, got)
		}
	}
	if got := world.reading("d.mp4").Video; got.Status != event.VideoRead || got.FramesStatus != event.CaptionUnreadable {
		t.Errorf("a video whose pictures do not decode may still have sound: %+v", got)
	}
	if tally := world.planner.Tally(); tally != (Tally{Read: 2, Unreadable: 3}) {
		t.Errorf("tally = %+v", tally)
	}
}

func TestACopyInTheSameRunIsReadOnce(t *testing.T) {
	world := newPlanWorld()
	world.planner.settings.MaxPerRun = 2
	world.planFrames(t, fstest.MapFS{"a.mp4": videoOf(meeting), "b.mp4": videoOf(meeting)})
	if world.reader.Opened != 1 || len(world.reading("b.mp4").Video.Frames) != 3 {
		t.Errorf("opened %d, copy = %+v", world.reader.Opened, world.reading("b.mp4"))
	}
	if tally := world.planner.Tally(); tally != (Tally{Read: 1, Reused: 1}) {
		t.Errorf("tally = %+v", tally)
	}
}

func TestACopyOfAStoredVideoReusesItsFrames(t *testing.T) {
	world := newPlanWorld()
	hash, err := hashOf(context.Background(), fstest.MapFS{"a.mp4": videoOf(meeting)}, "a.mp4")
	if err != nil {
		t.Fatal(err)
	}
	frame := event.VideoFrame{Image: event.Image{SHA256: "f1", Description: "um gráfico"}}
	stored := event.Video{SHA256: hash, Status: event.VideoRead, FramesStatus: event.CaptionDescribed, Frames: []event.VideoFrame{frame}}
	world.store.Events = append(world.store.Events, event.Event{UID: "x", Metadata: stored.Metadata()})
	world.planFrames(t, fstest.MapFS{"copia.mp4": videoOf(meeting)})
	if got := world.reading("copia.mp4"); got.Text != "Imagem: um gráfico" || world.loads != 0 || world.planner.Tally().Reused != 1 {
		t.Errorf("reading = %+v after %d loads", got, world.loads)
	}
}

func storedVideo(modified time.Time, video event.Video) event.Event {
	path := planRoot + "/a.mp4"
	metadata := event.File{Path: path, ModifiedAt: modified}.Metadata()
	maps.Copy(metadata, video.Metadata())
	return event.Event{UID: event.StableID(event.SourceFile, path), Source: event.SourceFile, Metadata: metadata}
}

func TestSettledVideosAreNotReadAgain(t *testing.T) {
	described := event.Video{SHA256: "antigo", Status: event.VideoRead, FramesStatus: event.CaptionDescribed}
	cases := map[string]struct {
		modified time.Time
		video    event.Video
		reads    int
	}{
		"described":           {planTime, described, 0},
		"unreadable":          {planTime, event.Video{Status: event.VideoUnreadable}, 0},
		"waiting":             {planTime, event.Video{Status: event.VideoRead, FramesStatus: event.CaptionPending}, 1},
		"only its sound":      {planTime, event.Video{SHA256: "antigo", Status: event.VideoRead}, 1},
		"stored by name only": {planTime, event.Video{}, 1},
		"file changed":        {planTime.Add(-time.Hour), described, 1},
	}
	for name, test := range cases {
		world := newPlanWorld()
		world.store.Events = append(world.store.Events, storedVideo(test.modified, test.video))
		files := fstest.MapFS{"a.mp4": videoOf(meeting)}
		count, err := world.planner.CountUnsettled(context.Background(), directoryOf(files), world.planner.Frames(world.describer))
		if err != nil || count != test.reads || world.reader.Opened != 0 {
			t.Errorf("%s: counted %d after opening %d (err %v), want %d", name, count, world.reader.Opened, err, test.reads)
		}
		world.planFrames(t, files)
		if len(world.planner.Readings()) != test.reads {
			t.Errorf("%s: readings = %+v, want %d", name, world.planner.Readings(), test.reads)
		}
	}
}

func TestAForgottenVideoIsNotWatched(t *testing.T) {
	world := newPlanWorld()
	world.store.Forgotten = map[string]bool{event.StableID(event.SourceFile, planRoot+"/a.mp4"): true}
	world.planFrames(t, fstest.MapFS{"a.mp4": videoOf(meeting)})
	if world.reader.Opened != 0 || len(world.planner.Readings()) != 0 {
		t.Errorf("opened %d, readings = %+v", world.reader.Opened, world.planner.Readings())
	}
}

func TestFailuresOfTheModelOrTheStoreStopThePlan(t *testing.T) {
	failure := errors.New("out of memory")
	breakings := map[string]func(*planWorld){
		"model": func(w *planWorld) { w.vision.FailWith = failure },
		"store": func(w *planWorld) { w.store.FailWith = failure },
	}
	for name, breakWorld := range breakings {
		world := newPlanWorld()
		breakWorld(world)
		err := world.planner.Plan(context.Background(), directoryOf(fstest.MapFS{"a.mp4": videoOf(meeting)}), world.planner.Frames(world.describer))
		if !errors.Is(err, failure) || len(world.planner.Readings()) != 0 {
			t.Errorf("%s: error = %v, readings = %+v", name, err, world.planner.Readings())
		}
	}
}

func TestACancelledRunMarksNothing(t *testing.T) {
	world := newPlanWorld()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	video := candidate{files: fstest.MapFS{"a.mp4": videoOf(meeting)}, path: "a.mp4", absolutePath: planRoot + "/a.mp4", size: 1}
	if err := world.planner.planVideo(ctx, video, world.planner.Frames(world.describer)); !errors.Is(err, context.Canceled) || len(world.planner.Readings()) != 0 {
		t.Errorf("error = %v, readings = %+v", err, world.planner.Readings())
	}
}
