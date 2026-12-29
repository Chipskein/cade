package config

import (
	"errors"
	"time"
)

// VideoLimits bound what is read from the videos of a run (#60). The file is
// read in parts, so its bytes cost time and not memory. Every picture described
// costs what an image does, hence two limits on them.
type VideoLimits struct {
	MaxVideoBytes   int64 `json:"max_video_bytes"`
	MaxVideoMinutes int   `json:"max_video_minutes"`
	// VideoFramesPerMinute and MaxFramesPerVideo are at most how many
	// pictures are described; a still screen gives fewer.
	VideoFramesPerMinute int `json:"video_frames_per_minute"`
	MaxFramesPerVideo    int `json:"max_frames_per_video"`
	// MaxVideosPerRun leaves the others for the next runs.
	MaxVideosPerRun int `json:"max_videos_per_run"`
}

// 8 GiB is about an hour of a phone's 1080p. An hour of video, with 60 pictures
// and its speech, takes about 4 minutes on an RTX 3060 and 45 on a 6-core CPU,
// so 5 per run keep the first ingestion bounded (docs/BENCHMARKS.md).
const (
	defaultMaxVideoBytes            = 8 << 30
	defaultMaxVideoMinutes          = 180
	defaultVideoFramesPerMinute     = 2
	defaultMaxFramesPerVideo        = 60
	defaultMaxVideosPerRun          = 5
	defaultBackgroundMaxVideoPerRun = 50
)

func defaultVideoLimits() VideoLimits {
	return VideoLimits{MaxVideoBytes: defaultMaxVideoBytes, MaxVideoMinutes: defaultMaxVideoMinutes,
		VideoFramesPerMinute: defaultVideoFramesPerMinute, MaxFramesPerVideo: defaultMaxFramesPerVideo, MaxVideosPerRun: defaultMaxVideosPerRun}
}

// MaxVideoDuration is ingest.max_video_minutes as a duration.
func (limits VideoLimits) MaxVideoDuration() time.Duration {
	return time.Duration(limits.MaxVideoMinutes) * time.Minute
}

var errVideoReadsNothing = errors.New("sources.video is true with sources.images and sources.audio false, expected at least one of them on: " +
	"images describes the pictures of a video, audio transcribes its sound")

// validateVideo rejects settings that would read nothing from a video, a
// mistake that would otherwise only show as videos never being found.
func (c Config) validateVideo() error {
	if !c.Sources.Video {
		return nil
	}
	if !c.Sources.Images && !c.Sources.Audio {
		return errVideoReadsNothing
	}
	limits := c.Ingest.VideoLimits
	return expectPositive("sources.video", []namedLimit{
		{"ingest.max_video_bytes", limits.MaxVideoBytes},
		{"ingest.max_video_minutes", int64(limits.MaxVideoMinutes)},
		{"ingest.video_frames_per_minute", int64(limits.VideoFramesPerMinute)},
		{"ingest.max_frames_per_video", int64(limits.MaxFramesPerVideo)},
		{"ingest.max_videos_per_run", int64(limits.MaxVideosPerRun)},
		{"ingest.background.max_videos_per_run", int64(c.Ingest.Background.MaxVideosPerRun)},
	})
}
