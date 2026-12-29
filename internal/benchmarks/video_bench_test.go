package benchmarks

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/framesample"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/ingest/videoplan"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/videofile"
)

const (
	// benchVideoEnv replaces the fixture, to measure another size or codec.
	benchVideoEnv = "CADE_BENCH_VIDEO"
	// benchVideo is 90 s of three screens in 720p, with two sentences.
	benchVideo         = "../../testdata/video/reuniao.mp4"
	videoMinutesMetric = "s/video-min"
)

func benchVideoPath() string {
	if path := os.Getenv(benchVideoEnv); path != "" {
		return path
	}
	return benchVideo
}

// readBenchVideo plans the video as a first ingestion does.
func readBenchVideo(b *testing.B, trackOf func(*videoplan.Planner) videoplan.Track) ingest.VideoReading {
	b.Helper()
	limits := config.Defaults().Ingest.VideoLimits
	settings := videoplan.Settings{MaxBytes: limits.MaxVideoBytes, MaxDuration: limits.MaxVideoDuration(), MaxPerRun: 1,
		Budget: framesample.Budget{PerMinute: limits.VideoFramesPerMinute, MaxPerVideo: limits.MaxFramesPerVideo}}
	planner := videoplan.NewPlanner(testfakes.NewFakeEventStore(), videofile.DecoderReader{}, settings, slog.New(slog.DiscardHandler))
	path := benchVideoPath()
	directory := videoplan.Directory{Files: onlyFile{FS: os.DirFS(filepath.Dir(path)), name: filepath.Base(path)}, Root: "/"}
	if err := planner.Plan(context.Background(), directory, trackOf(planner)); err != nil {
		b.Fatal(err)
	}
	return planner.Readings()["/"+filepath.Base(path)]
}

func reportPerVideoMinute(b *testing.B, reading ingest.VideoReading) {
	b.Helper()
	if reading.Video.Duration <= 0 {
		b.Fatalf("%s was not read: %+v", benchVideoPath(), reading)
	}
	b.ReportMetric(b.Elapsed().Seconds()/float64(b.N)/reading.Video.Duration.Minutes(), videoMinutesMetric)
	b.ReportMetric(float64(len(reading.Video.Frames)), "pictures")
}

// BenchmarkChooseFrames is what the pictures of a video cost before the model:
// hashing the file, decoding one each 10 s and comparing them.
func BenchmarkChooseFrames(b *testing.B) {
	load := func() (imagecaption.ClosableDescriber, error) { return &testfakes.FakeImageDescriber{}, nil }
	benchFrames(b, imagecaption.NewFrameDescriber(load, "fake", slog.New(slog.DiscardHandler)))
}

// BenchmarkDescribeVideo adds the vision model, already loaded.
func BenchmarkDescribeVideo(b *testing.B) {
	model := loadImageDescriber(b)
	load := func() (imagecaption.ClosableDescriber, error) { return model, nil }
	describer := imagecaption.NewFrameDescriber(load, "bench", slog.New(slog.DiscardHandler))
	readBenchVideo(b, func(p *videoplan.Planner) videoplan.Track { return p.Frames(describer) })
	benchFrames(b, describer)
}

func benchFrames(b *testing.B, describer *imagecaption.FrameDescriber) {
	b.Helper()
	var reading ingest.VideoReading
	for b.Loop() {
		reading = readBenchVideo(b, func(p *videoplan.Planner) videoplan.Track { return p.Frames(describer) })
	}
	reportPerVideoMinute(b, reading)
	reportMemory(b)
}

// BenchmarkTranscribeVideo is the speech of a video, with the model loaded.
func BenchmarkTranscribeVideo(b *testing.B) {
	listener, _ := benchListener(b)
	speech := func(p *videoplan.Planner) videoplan.Track { return p.Speech(listener) }
	reading := readBenchVideo(b, speech)
	for b.Loop() {
		reading = readBenchVideo(b, speech)
	}
	reportPerVideoMinute(b, reading)
	reportMemory(b)
}

// onlyFile hides the other files of the folder of a video.
type onlyFile struct {
	fs.FS
	name string
}

func (f onlyFile) ReadDir(path string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(f.FS, path)
	return slices.DeleteFunc(entries, func(entry fs.DirEntry) bool { return entry.Name() != f.name }), err
}
