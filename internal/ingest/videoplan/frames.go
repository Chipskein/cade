package videoplan

import (
	"context"
	"log/slog"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/framesample"
	"github.com/chipskein/cade/internal/imagecaption"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/videofile"
)

// FramesTrack describes the pictures of the videos.
type FramesTrack struct {
	describer  *imagecaption.FrameDescriber
	budget     framesample.Budget
	logger     *slog.Logger
	onProgress func(done, total int)
}

var _ Track = (*FramesTrack)(nil)

// Frames describes with describer, which the caller closes.
func (p *Planner) Frames(describer *imagecaption.FrameDescriber) *FramesTrack {
	return &FramesTrack{describer: describer, budget: p.settings.Budget, logger: p.logger, onProgress: func(int, int) {}}
}

// WithProgress reports how many pictures of the current video are described.
func (t *FramesTrack) WithProgress(onProgress func(done, total int)) *FramesTrack {
	t.onProgress = onProgress
	return t
}

func (t *FramesTrack) settled(reading ingest.VideoReading) bool {
	status := reading.Video.FramesStatus
	return status == event.CaptionDescribed || status == event.CaptionUnreadable
}

func (t *FramesTrack) borrow(from ingest.VideoReading, to *ingest.VideoReading) {
	to.Video.FramesStatus, to.Video.Frames, to.Video.Duration = from.Video.FramesStatus, from.Video.Frames, from.Video.Duration
}

func (t *FramesTrack) wait(to *ingest.VideoReading) { to.Video.FramesStatus = event.CaptionPending }

func (t *FramesTrack) read(ctx context.Context, opened openedVideo, to *ingest.VideoReading) error {
	to.Video.Duration, to.Video.Frames = opened.Duration(), nil
	shots, err := t.chosen(ctx, opened)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		t.logger.Debug("pictures of a video not read", "path", opened.path, "reason", err.Error())
		to.Video.FramesStatus = event.CaptionUnreadable
		return nil
	}
	if to.Video.Frames, err = t.described(ctx, shots); err != nil {
		return err
	}
	to.Video.FramesStatus = event.CaptionDescribed
	return nil
}

func (t *FramesTrack) chosen(ctx context.Context, video videofile.Video) ([]framesample.Shot, error) {
	sampler := framesample.NewSampler(t.budget.For(video.Duration()))
	err := video.Frames(ctx, framesample.CandidateInterval, func(frame videofile.Frame) error {
		sampler.Add(framesample.Shot{At: frame.At, Picture: imagecaption.ScaledFrame(frame.Image)})
		return nil
	})
	return sampler.Shots(), err
}

// described describes each picture once: a screen can come back to one it
// already showed.
func (t *FramesTrack) described(ctx context.Context, shots []framesample.Shot) ([]event.VideoFrame, error) {
	known := map[string]event.Image{}
	frames := make([]event.VideoFrame, len(shots))
	for index, shot := range shots {
		image, err := t.describeOnce(ctx, shot.Picture, known)
		if err != nil {
			return nil, err
		}
		frames[index] = event.VideoFrame{At: shot.At, Image: image}
		t.onProgress(index+1, len(shots))
	}
	return frames, nil
}

func (t *FramesTrack) describeOnce(ctx context.Context, picture llm.RGBImage, known map[string]event.Image) (event.Image, error) {
	hash := imagecaption.FrameHash(picture)
	if image, seen := known[hash]; seen {
		return image, nil
	}
	image, err := t.describer.Describe(ctx, picture)
	if err != nil {
		return event.Image{}, err
	}
	known[hash] = image
	return image, nil
}
