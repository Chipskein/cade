package config

import (
	"strings"
	"testing"
	"time"
)

func TestAudioIsOffByDefaultWithLimits(t *testing.T) {
	cfg := Defaults()
	if cfg.Sources.Audio {
		t.Error("sources.audio must start off: a new source is opt-in")
	}
	cfg.Sources.Audio = true
	if err := cfg.validate(); err != nil {
		t.Errorf("the defaults must be valid with audio on: %v", err)
	}
	if cfg.Ingest.MaxAudioDuration() != time.Duration(cfg.Ingest.MaxAudioMinutes)*time.Minute {
		t.Errorf("duration = %v for %d minutes", cfg.Ingest.MaxAudioDuration(), cfg.Ingest.MaxAudioMinutes)
	}
}

func TestAudioLimitsAreCheckedOnlyWhenOn(t *testing.T) {
	breakings := map[string]func(*IngestConfig){
		"ingest.max_audio_bytes is 0":               func(i *IngestConfig) { i.MaxAudioBytes = 0 },
		"ingest.max_audio_minutes is -1":            func(i *IngestConfig) { i.MaxAudioMinutes = -1 },
		"ingest.max_audios_per_run is 0":            func(i *IngestConfig) { i.MaxAudiosPerRun = 0 },
		"ingest.background.max_audios_per_run is 0": func(i *IngestConfig) { i.Background.MaxAudiosPerRun = 0 },
	}
	for want, breakLimit := range breakings {
		cfg := Defaults()
		breakLimit(&cfg.Ingest)
		if err := cfg.validate(); err != nil {
			t.Errorf("off: %v", err)
		}
		cfg.Sources.Audio = true
		if err := cfg.validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q, got %v", want, err)
		}
	}
}

func TestBackgroundLimitsReachTheSpeechModel(t *testing.T) {
	cfg := Defaults()
	cfg.Ingest.Background = BackgroundConfig{Threads: 3, GPULayers: 0, BusyPercent: 40, MaxImagesPerRun: 1, MaxAudiosPerRun: 7}
	limited := cfg.WithBackgroundLimits()
	if limited.Audio.Threads != 3 || limited.Audio.GPULayers != 0 || limited.Ingest.MaxAudiosPerRun != 7 {
		t.Errorf("audio = %+v, per run = %d", limited.Audio, limited.Ingest.MaxAudiosPerRun)
	}
}
