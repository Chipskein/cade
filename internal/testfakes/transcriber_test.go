package testfakes

import (
	"context"
	"errors"
	"testing"
)

func TestFakeTranscriberRepliesInOrderAndRepeatsTheLast(t *testing.T) {
	fake := &FakeTranscriber{Replies: []string{"um", "dois"}}
	for _, want := range []string{"um", "dois", "dois"} {
		if got, err := fake.TranscribeAudio(context.Background(), make([]float32, 3), 1); err != nil || got != want {
			t.Fatalf("expected %q, got %q (err %v)", want, got, err)
		}
	}
	if len(fake.Samples) != 3 || fake.Samples[0] != 3 {
		t.Fatalf("expected 3 calls of 3 samples, got %v", fake.Samples)
	}
}

func TestFakeTranscriberFails(t *testing.T) {
	failure := errors.New("out of memory")
	fake := &FakeTranscriber{FailWith: failure}
	if _, err := fake.TranscribeAudio(context.Background(), nil, 1); !errors.Is(err, failure) {
		t.Fatalf("expected %v, got %v", failure, err)
	}
}
