package config

import (
	"fmt"
	"time"
)

// AudioConfig locates the speech model, which `ingest` loads to transcribe
// audios (#59); `ask` never does. ContextTokens holds one part of an audio
// (up to 30 s) and its transcript.
type AudioConfig struct {
	ModelConfig
	// ProjectorPath is the mmproj GGUF released with the speech model.
	ProjectorPath string `json:"projector_path"`
}

// audioContextTokens holds the ~400 tokens of a 30 s part, the prompt and a
// 448-token transcript.
const audioContextTokens = 1024

// Audio limits (#59). A read holds the whole file in memory, hence the bytes:
// 256 MiB is over 4 hours of a phone's m4a. The minutes bound one file and the
// count one run, so a folder of recordings does not hold up the first
// ingestion for hours on a CPU (docs/BENCHMARKS.md).
const (
	defaultMaxAudioBytes            = 256 << 20
	defaultMaxAudioMinutes          = 180
	defaultMaxAudiosPerRun          = 20
	defaultBackgroundMaxAudioPerRun = 200
)

func defaultAudio() AudioConfig {
	return AudioConfig{
		ModelConfig:   ModelConfig{ModelPath: defaultAudioModelPath, ContextTokens: audioContextTokens, GPULayers: defaultGPULayers},
		ProjectorPath: defaultAudioProjectorPath,
	}
}

// MaxAudioDuration is ingest.max_audio_minutes as a duration.
func (ingest IngestConfig) MaxAudioDuration() time.Duration {
	return time.Duration(ingest.MaxAudioMinutes) * time.Minute
}

// validateAudioLimits rejects limits that would transcribe nothing, a mistake
// that would otherwise only show as audios never being found.
func (c Config) validateAudioLimits() error {
	if !c.Sources.Audio {
		return nil
	}
	return expectPositive("sources.audio", []namedLimit{
		{"ingest.max_audio_bytes", c.Ingest.MaxAudioBytes},
		{"ingest.max_audio_minutes", int64(c.Ingest.MaxAudioMinutes)},
		{"ingest.max_audios_per_run", int64(c.Ingest.MaxAudiosPerRun)},
		{"ingest.background.max_audios_per_run", int64(c.Ingest.Background.MaxAudiosPerRun)},
	})
}

// namedLimit is a limit under its name in the config file.
type namedLimit struct {
	field string
	value int64
}

// expectPositive reports the first limit that would let nothing through while
// source is on.
func expectPositive(source string, limits []namedLimit) error {
	for _, limit := range limits {
		if limit.value <= 0 {
			return fmt.Errorf("%s is %d, expected a positive number with %s on", limit.field, limit.value, source)
		}
	}
	return nil
}
