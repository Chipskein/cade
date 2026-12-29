package storage

import (
	"context"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/representation"
)

// ForgetProgress observes a long deletion: done events so far.
type ForgetProgress func(done int)

// EventForgetter erases events for good, on every computer of the user: the
// next `cade sync` takes the deletion to the others (#124).
type EventForgetter interface {
	// ForgetEvents erases the events uids names and keeps them from being
	// ingested again, returning how many were stored. It gives the space back
	// to the disk once, at the end, even when interrupted. progress may be nil.
	//
	//	removed, err := store.ForgetEvents(ctx, []string{ev.UID}, nil)
	ForgetEvents(ctx context.Context, uids []string, progress ForgetProgress) (int, error)
}

// ChangeStream is one line of numbered changes a computer sends another: a
// source's events, or the events the user forgot. Each has its own position,
// so a source added to sync.sources later is sent from its beginning.
type ChangeStream string

// ForgottenStream cannot be mistaken for a source, whose name is a file name
// without extension.
const ForgottenStream ChangeStream = "/forgotten"

// StreamOf is the stream of source's events.
func StreamOf(source event.Source) ChangeStream {
	return ChangeStream(source)
}

// EverythingAgain is the position of a stream to be received from the start,
// what this computer sent the other included.
const EverythingAgain int64 = -1

// ChangeRequest asks for the changes of Stream after position After, for the
// computer whose id is For: what came from it is left out.
type ChangeRequest struct {
	Stream ChangeStream
	After  int64
	For    string
	Limit  int
}

// ChangePage is what a request finds, oldest change first. Next is where the
// following request starts; Done means nothing was left when it was read.
type ChangePage struct {
	Events    []SyncedEvent
	Forgotten []ForgottenEvent
	Next      int64
	Done      bool
}

// FileOrigin is a file as its own computer knows it. Version orders what that
// computer said of the file: the highest is the latest.
type FileOrigin struct {
	Computer event.Computer
	UID      string
	Version  int64
}

// SyncedEvent is an event with everything another computer needs to answer
// with it, so nothing a model derived is derived twice.
type SyncedEvent struct {
	Event event.Event
	// Origin is set for files only.
	Origin          FileOrigin
	Representations []OwnedRepresentation
	FileVersions    []FileModification
	Chunks          []SyncedChunk
}

// OwnedRepresentation is a representation and the entity it describes.
type OwnedRepresentation struct {
	Owner EntityKey
	representation.Representation
}

// SyncedChunk is a Chunk with its vector as stored, one signed byte per
// dimension, which crosses to another computer unchanged.
type SyncedChunk struct {
	Ordinal int
	Start   int
	End     int
	Vector  []byte
}

// ForgottenEvent is an event the user erased, by the UID it has on Computer
// (a file's own), or everywhere when Computer is empty.
type ForgottenEvent struct {
	Source   event.Source
	Computer string
	UID      string
}

// ChangeReader reads what another computer may lack.
type ChangeReader interface {
	// InstallationID names this database among the user's computers.
	InstallationID(ctx context.Context) (string, error)
	// LastChange is the highest position given so far in stream.
	LastChange(ctx context.Context, stream ChangeStream) (int64, error)
	// Changes reads one page. A file of this computer comes with its id in
	// Origin, without a name: only the config knows it.
	//
	//	page, err := store.Changes(ctx, storage.ChangeRequest{Stream: "git", For: peer, Limit: 200})
	Changes(ctx context.Context, request ChangeRequest) (ChangePage, error)
}
