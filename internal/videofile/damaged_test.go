package videofile

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"
)

func TestGuardedContainsAPanicAndAStuckDecoder(t *testing.T) {
	if err := guarded(time.Minute, func() error { panic("index out of range") }); !errors.Is(err, ErrDecoderPanic) {
		t.Errorf("panic = %v", err)
	}
	release := make(chan struct{})
	defer close(release)
	if err := guarded(time.Millisecond, func() error { <-release; return nil }); !errors.Is(err, ErrDecoderStuck) {
		t.Errorf("stuck = %v", err)
	}
	if err := guarded(time.Minute, func() error { return nil }); err != nil {
		t.Errorf("fine = %v", err)
	}
}

// A damaged file gives an error or fewer pictures, never a panic.
func TestADamagedVideoNeverPanics(t *testing.T) {
	for _, name := range []string{"h264.mp4", "vp8.webm", "vp9.webm", "h265-10bit.mp4", "av1.webm"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			whole := readFixture(t, name)
			for position := 0; position < len(whole); position += len(whole)/25 + 1 {
				damaged := bytes.Clone(whole)
				damaged[position] ^= 0xFF
				for _, raw := range [][]byte{damaged, whole[:position]} {
					readDamaged(t, raw)
				}
			}
		})
	}
}

func readDamaged(t *testing.T, raw []byte) {
	t.Helper()
	video, err := DecoderReader{}.Open(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return
	}
	// A damaged clock can promise years.
	every := max(video.Duration()/10, time.Second)
	if err := video.Frames(context.Background(), every, func(Frame) error { return nil }); errors.Is(err, ErrDecoderPanic) || errors.Is(err, ErrDecoderStuck) {
		t.Logf("contained: %v", err)
	}
}
