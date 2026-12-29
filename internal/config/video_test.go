package config

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func withVideo(cfg Config) Config {
	cfg.Sources.Video, cfg.Sources.Images = true, true
	return cfg
}

func TestVideoIsOffByDefaultWithLimits(t *testing.T) {
	cfg := Defaults()
	if cfg.Sources.Video {
		t.Error("sources.video must start off: a new source is opt-in")
	}
	if err := withVideo(cfg).validate(); err != nil {
		t.Errorf("the defaults must be valid with video on: %v", err)
	}
	if got := cfg.Ingest.MaxVideoDuration(); got != 3*time.Hour {
		t.Errorf("duration = %v", got)
	}
}

func TestVideoNeedsImagesOrAudio(t *testing.T) {
	cfg := Defaults()
	cfg.Sources.Video = true
	if err := cfg.validate(); !errors.Is(err, errVideoReadsNothing) {
		t.Errorf("neither: %v", err)
	}
	cfg.Sources.Audio = true
	if err := cfg.validate(); err != nil {
		t.Errorf("audio alone is enough: %v", err)
	}
}

func TestVideoLimitsAreCheckedOnlyWhenOn(t *testing.T) {
	breakings := map[string]func(*IngestConfig){
		"ingest.max_video_bytes is 0":               func(i *IngestConfig) { i.MaxVideoBytes = 0 },
		"ingest.max_video_minutes is -1":            func(i *IngestConfig) { i.MaxVideoMinutes = -1 },
		"ingest.video_frames_per_minute is 0":       func(i *IngestConfig) { i.VideoFramesPerMinute = 0 },
		"ingest.max_frames_per_video is 0":          func(i *IngestConfig) { i.MaxFramesPerVideo = 0 },
		"ingest.max_videos_per_run is 0":            func(i *IngestConfig) { i.MaxVideosPerRun = 0 },
		"ingest.background.max_videos_per_run is 0": func(i *IngestConfig) { i.Background.MaxVideosPerRun = 0 },
	}
	for want, breakLimit := range breakings {
		cfg := Defaults()
		breakLimit(&cfg.Ingest)
		if err := cfg.validate(); err != nil {
			t.Errorf("off: %v", err)
		}
		if err := withVideo(cfg).validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q, got %v", want, err)
		}
	}
}

func TestBackgroundReplacesTheVideosPerRun(t *testing.T) {
	cfg := Defaults()
	cfg.Ingest.Background.MaxVideosPerRun = 7
	if got := cfg.WithBackgroundLimits().Ingest.MaxVideosPerRun; got != 7 {
		t.Errorf("per run = %d, want 7", got)
	}
}
