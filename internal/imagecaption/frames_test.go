package imagecaption

import (
	"context"
	"errors"
	"image"
	"io"
	"log/slog"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/testfakes"
)

func TestAFrameIsScaledAndDescribed(t *testing.T) {
	loads, model := 0, &testfakes.FakeImageDescriber{Reply: "Um terminal com um erro."}
	load := func() (ClosableDescriber, error) { loads++; return model, nil }
	describer := NewFrameDescriber(load, "vision.gguf", slog.New(slog.NewJSONHandler(io.Discard, nil)))
	picture := ScaledFrame(image.NewRGBA(image.Rect(0, 0, 1920, 1080)))
	if picture.Width != decodeLimits.MaxSide || picture.Height != 576 {
		t.Fatalf("scaled to %dx%d", picture.Width, picture.Height)
	}
	described, err := describer.Describe(context.Background(), picture)
	if err != nil || described.Status != event.CaptionDescribed || described.Description == "" || described.SHA256 != FrameHash(picture) ||
		described.Model != "vision.gguf" || described.PromptVersion != PromptVersion {
		t.Fatalf("described = %+v (%v)", described, err)
	}
	if _, err := describer.Describe(context.Background(), picture); err != nil || loads != 1 {
		t.Errorf("expected one load for two pictures, got %d (%v)", loads, err)
	}
	if err := describer.Close(); err != nil || !model.Closed {
		t.Errorf("expected the model freed (%v)", err)
	}
}

func TestThePlannerSharesItsModelWithTheFrames(t *testing.T) {
	loads := 0
	failure := errors.New("out of memory")
	load := func() (ClosableDescriber, error) { loads++; return nil, failure }
	planner := NewPlanner(testfakes.NewFakeEventStore(), load, Settings{}, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if _, err := planner.FrameDescriber().Describe(context.Background(), llm.RGBImage{}); !errors.Is(err, failure) || loads != 1 {
		t.Errorf("error = %v after %d loads", err, loads)
	}
}

func TestFrameHashDependsOnPixelsAndShape(t *testing.T) {
	pixels := make([]byte, 24)
	wide, tall := llm.RGBImage{Width: 4, Height: 2, Pixels: pixels}, llm.RGBImage{Width: 2, Height: 4, Pixels: pixels}
	other := llm.RGBImage{Width: 4, Height: 2, Pixels: append([]byte{1}, pixels[1:]...)}
	if FrameHash(wide) == FrameHash(tall) || FrameHash(wide) == FrameHash(other) {
		t.Error("different pictures share a hash")
	}
}
