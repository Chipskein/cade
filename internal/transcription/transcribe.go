package transcription

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/chipskein/cade/internal/audiofile"
	"github.com/chipskein/cade/internal/llm"
)

// MaxTokens bounds the reply to one segment: 30 s of fast speech is about 130
// words, under 300 tokens. A model repeating itself stops here.
const MaxTokens = 448

// ContextTokens holds a segment (about 400 tokens), its reply and the prompt.
const ContextTokens = 1024

// silencePower is about -60 dBFS, below any recorded voice. Such a segment is
// not given to the model, which can make up speech for silence.
const silencePower = 1e-6

// Part is what was said in a stretch of an audio; Text is empty when nobody
// speaks.
type Part struct {
	Start time.Duration
	Text  string
}

// ErrTooLong is an audio longer than the limit.
var ErrTooLong = errors.New("audio too long")

// Length plays stream to its end to learn how long it is, and gives up with
// ErrTooLong past limit: a header can say anything.
//
//	length, err := transcription.Length(ctx, stream, 2*time.Hour)
func Length(ctx context.Context, stream audiofile.Stream, limit time.Duration) (time.Duration, error) {
	block := make([]float32, readBlock)
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		count, err := stream.Read(block)
		total += count
		if length := lengthOf(total); length > limit {
			return length, fmt.Errorf("over %v of audio, limit %v: %w", length, limit, ErrTooLong)
		}
		if errors.Is(err, io.EOF) {
			return lengthOf(total), nil
		}
		if err != nil {
			return 0, fmt.Errorf("read audio after %v: %w", lengthOf(total), err)
		}
	}
}

// ModelError is a failure of the model, as opposed to one of the file: it
// stops a run, since every other audio would fail too.
type ModelError struct{ Cause error }

func (e ModelError) Error() string { return "transcribe audio: " + e.Cause.Error() }

func (e ModelError) Unwrap() error { return e.Cause }

// Transcribe writes down stream, part by part. progress, when not nil, gets
// how much of the audio is done after each part.
//
//	parts, err := transcription.Transcribe(ctx, stream, model, nil)
func Transcribe(ctx context.Context, stream audiofile.Stream, model llm.Transcriber, progress func(done time.Duration)) ([]Part, error) {
	segments := segmenter{stream: stream}
	var parts []Part
	for {
		next, err := segments.next()
		if errors.Is(err, io.EOF) {
			return parts, nil
		}
		if err != nil {
			return nil, err
		}
		text, err := transcribeSegment(ctx, model, next)
		if err != nil {
			return nil, ModelError{Cause: err}
		}
		parts = append(parts, Part{Start: next.start, Text: text})
		if progress != nil {
			progress(next.start + lengthOf(len(next.samples)))
		}
	}
}

func transcribeSegment(ctx context.Context, model llm.Transcriber, part segment) (string, error) {
	if power(part.samples) < silencePower {
		return "", ctx.Err()
	}
	reply, err := model.TranscribeAudio(ctx, part.samples, MaxTokens)
	if err != nil {
		return "", err
	}
	return spokenText(reply), nil
}
