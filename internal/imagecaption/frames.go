package imagecaption

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	"log/slog"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/imagefile"
	"github.com/chipskein/cade/internal/llm"
)

// FrameDescriber describes the pictures of a video, which are already decoded
// (#60). They do not count towards the images of a run: a video has its own
// limits.
type FrameDescriber struct {
	describer *lazyDescriber
}

// NewFrameDescriber describes as model, loading it for the first picture.
//
//	describer := imagecaption.NewFrameDescriber(load, "Qwen3.5-2B-Q4_K_M.gguf", logger)
//	defer describer.Close()
func NewFrameDescriber(load DescriberLoader, model string, logger *slog.Logger) *FrameDescriber {
	return &FrameDescriber{describer: newLazyDescriber(load, model, logger)}
}

// FrameDescriber shares the planner's model, so a run never loads it twice.
func (p *Planner) FrameDescriber() *FrameDescriber {
	return &FrameDescriber{describer: p.describer}
}

// ScaledFrame is picture as the model sees it, small enough to keep many.
func ScaledFrame(picture image.Image) llm.RGBImage {
	return imagefile.Scaled(picture, decodeLimits.MaxSide)
}

// FrameHash identifies a scaled picture by its pixels: a picture of a video has
// no file of its own.
func FrameHash(picture llm.RGBImage) string {
	size := binary.BigEndian.AppendUint32(nil, uint32(picture.Width))
	digest := sha256.New()
	digest.Write(size)
	digest.Write(picture.Pixels)
	return hex.EncodeToString(digest.Sum(nil))
}

// Describe returns the description of a picture made by ScaledFrame. An error
// is a failure of the model.
func (d *FrameDescriber) Describe(ctx context.Context, picture llm.RGBImage) (event.Image, error) {
	caption, err := d.describer.describe(ctx, picture)
	if err != nil {
		return event.Image{}, err
	}
	return event.Image{SHA256: FrameHash(picture), Width: picture.Width, Height: picture.Height, Status: event.CaptionDescribed,
		Model: d.describer.model, PromptVersion: PromptVersion, Description: caption.Description, VisibleText: caption.VisibleText}, nil
}

// Close frees the model, if it was loaded.
func (d *FrameDescriber) Close() error {
	return d.describer.Close()
}
