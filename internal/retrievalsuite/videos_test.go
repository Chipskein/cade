package retrievalsuite

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/config"
	"github.com/chipskein/cade/internal/evalimages"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/framesample"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/ingest/filesource"
	"github.com/chipskein/cade/internal/ingest/videoplan"
	"github.com/chipskein/cade/internal/llm/llamacpp"
	"github.com/chipskein/cade/internal/testfakes"
	"github.com/chipskein/cade/internal/transcription"
	"github.com/chipskein/cade/internal/videofile"
)

const (
	videoFixtures = "../../testdata/video"
	shippedVideos = "../../testdata/queries/videos.json"
	// writeVideosEnv=1 stores what the models read now.
	writeVideosEnv = "CADE_WRITE_VIDEOS"
	meetingVideo   = "reuniao.mp4"
)

func loadShippedVideos(t *testing.T) WatchedVideos {
	t.Helper()
	file, err := os.Open(shippedVideos)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	videos, err := LoadVideos(file)
	if err != nil {
		t.Fatal(err)
	}
	return videos
}

func videoEventOf(fixture string) CorpusEvent {
	return CorpusEvent{ID: "v", Source: event.SourceFile, Video: fixture, Metadata: event.File{Path: "/home/eu/videos/" + fixture}.Metadata()}
}

func TestFillVideosPlacesWhatWasRead(t *testing.T) {
	watched := WatchedVideo{Frames: []WatchedFrame{{AtMS: 20000, Description: "um gráfico"}}, Speech: Transcript{Parts: []TranscriptPart{{0, "bom dia"}}}}
	corpus := Corpus{Events: []CorpusEvent{videoEventOf("a.mp4"), {ID: "commit", Source: event.SourceGit, Content: "fix"}}}
	if err := corpus.FillVideos(WatchedVideos{"a.mp4": watched}); err != nil {
		t.Fatal(err)
	}
	filled := corpus.Events[0]
	video := (event.Event{Metadata: filled.Metadata}).Video()
	if filled.Content != "a.mp4\nÁudio: bom dia\fImagem: um gráfico" || len(video.PartStarts) != 2 || video.PartStarts[1] != 20*time.Second {
		t.Errorf("content = %q, video = %+v", filled.Content, video)
	}
	if corpus.Events[1].Content != "fix" {
		t.Errorf("the other event changed: %+v", corpus.Events[1])
	}
}

func TestFillVideosRejectsWhatItCannotPlace(t *testing.T) {
	onGit := videoEventOf("a.mp4")
	onGit.Source = event.SourceGit
	for name, corpusEvent := range map[string]CorpusEvent{"no reading": videoEventOf("outro.mp4"), "not a file": onGit} {
		corpus := Corpus{Events: []CorpusEvent{corpusEvent}}
		if err := corpus.FillVideos(WatchedVideos{"a.mp4": {}}); err == nil || !strings.Contains(err.Error(), corpusEvent.Video) {
			t.Errorf("%s: error = %v, want it to name %q", name, err, corpusEvent.Video)
		}
	}
}

func TestLoadVideosRejectsAnotherShape(t *testing.T) {
	if _, err := LoadVideos(strings.NewReader(`["a.mp4"]`)); err == nil {
		t.Error("expected a list to be rejected")
	}
}

// The three screens of the fixture are found, at the instants of the stored
// reading, without a model.
func TestShippedVideoShowsEachScreenOnce(t *testing.T) {
	describer := imagecaption.NewFrameDescriber(func() (imagecaption.ClosableDescriber, error) {
		return &testfakes.FakeImageDescriber{Reply: "uma tela"}, nil
	}, "fake", slog.New(slog.DiscardHandler))
	planner := fixturePlanner()
	readFixture(t, planner, planner.Frames(describer))
	seen, stored := fixtureReading(t, planner).Video.Frames, loadShippedVideos(t)[meetingVideo].Frames
	if len(seen) != 3 || len(stored) != len(seen) {
		t.Fatalf("expected 3 screens, got %d and %d stored", len(seen), len(stored))
	}
	for index, frame := range seen {
		if frame.At.Milliseconds() != stored[index].AtMS {
			t.Errorf("screen %d at %v, stored at %d ms", index, frame.At, stored[index].AtMS)
		}
	}
}

func fixturePlanner() *videoplan.Planner {
	limits := config.Defaults().Ingest.VideoLimits
	settings := videoplan.Settings{MaxBytes: limits.MaxVideoBytes, MaxDuration: limits.MaxVideoDuration(), MaxPerRun: limits.MaxVideosPerRun,
		Budget: framesample.Budget{PerMinute: limits.VideoFramesPerMinute, MaxPerVideo: limits.MaxFramesPerVideo}}
	return videoplan.NewPlanner(testfakes.NewFakeEventStore(), videofile.DecoderReader{}, settings, slog.New(slog.DiscardHandler))
}

func readFixture(t *testing.T, planner *videoplan.Planner, track videoplan.Track) {
	t.Helper()
	directory := videoplan.Directory{Files: os.DirFS(videoFixtures), Root: "/videos", Options: filesource.Options{}}
	if err := planner.Plan(context.Background(), directory, track); err != nil {
		t.Fatal(err)
	}
}

func fixtureReading(t *testing.T, planner *videoplan.Planner) ingest.VideoReading {
	t.Helper()
	reading, planned := planner.Readings()["/videos/"+meetingVideo]
	if !planned || reading.Video.Status != event.VideoRead {
		t.Fatalf("%s = %+v", meetingVideo, reading)
	}
	return reading
}

// TestShippedVideosWithModels compares the stored reading with what the models
// see and hear now; CADE_WRITE_VIDEOS=1 stores the new one.
func TestShippedVideosWithModels(t *testing.T) {
	vision, eyes := os.Getenv(evalimages.GenerationModelEnv), os.Getenv(evalimages.VisionProjectorEnv)
	speech, ears := os.Getenv(audioModelEnv), os.Getenv(audioProjectorEnv)
	if vision == "" || eyes == "" || speech == "" || ears == "" {
		t.Skip("the vision and speech models are not all set; skipping")
	}
	planner := fixturePlanner()
	watchFixture(t, planner, vision, eyes)
	hearVideoFixture(t, planner, speech, ears)
	read := watchedOf(fixtureReading(t, planner), filepath.Base(vision))
	if os.Getenv(writeVideosEnv) != "" {
		writeFixtureJSON(t, shippedVideos, WatchedVideos{meetingVideo: read})
		return
	}
	stored, _ := loadShippedVideos(t)[meetingVideo].reading()
	now, _ := read.reading()
	if wrong, words := transcription.WordErrors(stored, now); wrong*100 > words*maxDriftPercent {
		t.Errorf("%d of %d words differ\n stored %s\n read   %s", wrong, words, stored, now)
	}
}

func watchFixture(t *testing.T, planner *videoplan.Planner, model, projector string) {
	t.Helper()
	settings := config.Defaults()
	describer := imagecaption.NewFrameDescriber(func() (imagecaption.ClosableDescriber, error) {
		return llamacpp.LoadImageDescriber(llamacpp.ModelOptions{Path: model, ContextTokens: settings.Vision.ContextTokens, GPULayers: settings.Generation.GPULayers}, projector)
	}, filepath.Base(model), slog.New(slog.DiscardHandler))
	defer describer.Close()
	readFixture(t, planner, planner.Frames(describer))
}

func hearVideoFixture(t *testing.T, planner *videoplan.Planner, model, projector string) {
	t.Helper()
	settings := config.Defaults().Audio
	listener := fixtureListener(func() (transcription.ClosableTranscriber, error) {
		return llamacpp.LoadAudioTranscriber(llamacpp.ModelOptions{Path: model, ContextTokens: settings.ContextTokens, GPULayers: settings.GPULayers}, projector)
	})
	defer listener.Close()
	readFixture(t, planner, planner.Speech(listener))
}

func watchedOf(reading ingest.VideoReading, model string) WatchedVideo {
	watched := WatchedVideo{Model: model, Prompt: imagecaption.PromptVersion, Speech: Transcript{Model: reading.Speech.Model, Revision: reading.Speech.Revision}}
	for _, frame := range reading.Video.Frames {
		watched.Frames = append(watched.Frames, WatchedFrame{AtMS: frame.At.Milliseconds(), Description: frame.Image.Description, VisibleText: frame.Image.VisibleText})
	}
	for index, text := range strings.Split(reading.Speech.Transcript, event.TranscriptSeparator) {
		watched.Speech.Parts = append(watched.Speech.Parts, TranscriptPart{StartMS: reading.Speech.PartStarts[index].Milliseconds(), Text: text})
	}
	return watched
}
