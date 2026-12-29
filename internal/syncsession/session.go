// Package syncsession is the conversation of two computers syncing (#124),
// over any connection: what a process ssh started writes and reads, or one on
// the local network. One side calls, the other answers; each ends up with what
// it lacked.
package syncsession

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/syncdata"
)

// ErrSameInstallation means both sides have the same id: one database is a
// copy of the other, and would take the other's files for its own.
var ErrSameInstallation = errors.New("both computers have the same installation id: one database is a copy of the other")

// ErrConnectionLost means the other side went away before the end. What was
// received until then is kept, and the next sync goes on from there.
var ErrConnectionLost = errors.New("the connection ended before the sync did")

// ErrUnexpectedComputer means someone else answered.
var ErrUnexpectedComputer = errors.New("another computer answered")

// NewerFormatError means the other cade is newer and may say what this one
// would misread.
type NewerFormatError struct {
	Computer event.Computer
	Format   int
}

func (e NewerFormatError) Error() string {
	return fmt.Sprintf("%q speaks sync format %d and this cade up to %d; update cade here", e.Computer.Label(), e.Format, syncdata.FormatVersion)
}

// Side is one computer of the conversation.
type Side struct {
	Store storage.SyncStore
	// Self is this installation, with the name the user gave it.
	Self event.Computer
	// Expected, if set, is the only id accepted from the other side.
	Expected string
	// Sources are the ones the user chose to send.
	Sources []event.Source
	// EmbeddingModel made the vectors stored here.
	EmbeddingModel string
	// FaceModel, if set, sends and keeps the faces it found in photos.
	FaceModel string
	// Redact masks what arrives, as ingestion does here.
	Redact bool
	// Full asks for everything again.
	Full bool
	Now  func() time.Time
	// Watch, if set, hears how it goes.
	Watch func(Progress)
}

// Progress is how far a sync went.
type Progress struct {
	Received syncdata.Report
	Sent     int
}

// Result is what a sync did.
type Result struct {
	Progress
	With event.Computer
	// OtherModel: the vectors were left out, since each side has its own
	// embedding model.
	OtherModel bool
}

// Call talks first: it receives, then sends.
//
//	result, err := side.Call(ctx, connection)
func (s Side) Call(ctx context.Context, connection io.ReadWriter) (Result, error) {
	talk, err := s.open(ctx, connection)
	if err != nil {
		return Result{}, err
	}
	defer talk.close()
	for _, step := range []func() error{talk.sayHello, talk.hearHello, talk.checkHello, talk.sayWant, talk.hearWant, talk.receive, talk.send, talk.hearDone} {
		if err := step(); err != nil {
			return talk.result, connectionError(err)
		}
	}
	return talk.result, s.Store.RecordSync(ctx, talk.result.With, s.Now())
}

// Answer waits for the other side to talk first.
func (s Side) Answer(ctx context.Context, connection io.ReadWriter) (Result, error) {
	talk, err := s.open(ctx, connection)
	if err != nil {
		return Result{}, err
	}
	defer talk.close()
	// The hello goes out before the other's is checked, so both sides can tell
	// their user what is wrong.
	for _, step := range []func() error{talk.hearHello, talk.sayHello, talk.checkHello, talk.hearWant, talk.sayWant, talk.send, talk.receive, talk.sayDone} {
		if err := step(); err != nil {
			return talk.result, connectionError(err)
		}
	}
	return talk.result, s.Store.RecordSync(ctx, talk.result.With, s.Now())
}

// Refuse tells the calling side why this computer cannot sync now.
func Refuse(connection io.Writer, reason string) error {
	writer, err := syncdata.NewWriter(connection)
	if err != nil {
		return err
	}
	return errors.Join(writer.Write(syncdata.Message{Kind: syncdata.KindFailure, Failure: reason}), writer.Close())
}

func connectionError(err error) error {
	for _, lost := range []error{io.EOF, io.ErrUnexpectedEOF, io.ErrClosedPipe, os.ErrClosed, syscall.EPIPE} {
		if errors.Is(err, lost) {
			return fmt.Errorf("%w (%w)", ErrConnectionLost, err)
		}
	}
	return err
}
