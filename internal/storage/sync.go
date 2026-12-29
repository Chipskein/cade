package storage

import (
	"context"
	"time"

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

// FacesStream has the photos searched for faces and what the user said of
// them; ForgottenFacesStream, the faces to erase, which goes out even when the
// faces do not.
const (
	FacesStream          ChangeStream = "/faces"
	ForgottenFacesStream ChangeStream = "/forgotten-faces"
)

// EveryStream holds the position of the streams that have none of their own.
const EveryStream ChangeStream = "/every"

// PositionIn is stream's position among positions, 0 before any.
func PositionIn(positions map[ChangeStream]int64, stream ChangeStream) int64 {
	if position, named := positions[stream]; named {
		return position
	}
	return positions[EveryStream]
}

// StreamOf is the stream of source's events.
func StreamOf(source event.Source) ChangeStream {
	return ChangeStream(source)
}

// EverythingAgain is the position of a stream to be received from the start,
// what this computer sent the other included.
const EverythingAgain int64 = -1

// ChangeRequest asks for the changes of Stream after position After, for the
// computer whose id is For: what came from it is left out, unless Again says it
// lost what it had.
type ChangeRequest struct {
	Stream ChangeStream
	After  int64
	For    string
	Again  bool
	Limit  int
}

// ChangePage is what a request finds, oldest change first. Next is where the
// following request starts; Done means nothing was left when it was read.
type ChangePage struct {
	Events    []SyncedEvent
	Forgotten []ForgottenEvent
	// Faces and ForgottenFaces are of the streams of their name.
	Faces          []SyncedFaces
	ForgottenFaces []ForgottenFace
	Next           int64
	Done           bool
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
	// Change is the position of its last write on the computer sending it.
	Change int64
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

// Receipt is how a stored event got here: Change is its position on the
// computer From, both zero once it was written here, and FileVersion the
// version of a file of another computer.
type Receipt struct {
	From        string
	Change      int64
	FileVersion int64
}

// SyncBatch stores what another computer sent in one transaction, together
// with the position it leads to: an interrupted sync never remembers having
// received what it did not store.
type SyncBatch interface {
	StoredEvent(ctx context.Context, uid string) (event.Event, bool, error)
	IsForgotten(ctx context.Context, uid string) (bool, error)
	// ReceiptOf says how the stored event uid got here.
	ReceiptOf(ctx context.Context, uid string) (Receipt, error)
	// SaveSynced stores synced in place of what has its UID, as received from
	// the computer whose id is from. A representation already stored stays if
	// Representation.Supersedes says so.
	SaveSynced(ctx context.Context, synced SyncedEvent, from string) error
	// ForgetSynced erases an event the user forgot on the computer from and
	// remembers it, stored here or not. uid is the event's UID here.
	ForgetSynced(ctx context.Context, uid string, gone ForgottenEvent, from string) (bool, error)
	// MergeFaces keeps the faces of a photo stored here, unless they are
	// already, and what was said last of each. It reports whether anything
	// changed; a photo this database does not have is left alone.
	MergeFaces(ctx context.Context, faces SyncedFaces, from string) (bool, error)
	// ForgetFace erases a face forgotten on the computer from, and keeps it
	// from being found again.
	ForgetFace(ctx context.Context, gone ForgottenFace, from string) (bool, error)
	// SetReceived records the position reached in a stream of from.
	SetReceived(ctx context.Context, from string, stream ChangeStream, change int64) error
	Commit() error
	Rollback() error
}

// ChangeWriter stores what another computer sent.
type ChangeWriter interface {
	BeginSync(ctx context.Context) (SyncBatch, error)
	// FinishSync erases from the disk what the batches forgot or replaced.
	FinishSync(ctx context.Context, forgotten int) error
	// Received is how far each stream of a computer was received.
	Received(ctx context.Context, from string) (map[ChangeStream]int64, error)
}

// SyncedComputer is another computer of the user this one has synced or
// paired with.
type SyncedComputer struct {
	event.Computer
	// Address and PublicKey are set once paired on the local network.
	Address   string
	PublicKey []byte
	// LastSyncAt is zero before the first complete sync.
	LastSyncAt time.Time
}

// ComputerIndex remembers the user's other computers.
type ComputerIndex interface {
	// Computers lists them by name.
	Computers(ctx context.Context) ([]SyncedComputer, error)
	// RecordSync notes a complete sync, and the computer's current name.
	RecordSync(ctx context.Context, computer event.Computer, at time.Time) error
	// PairComputer keeps the key and address computer has on the local
	// network; without a key it is not let in any more.
	PairComputer(ctx context.Context, computer SyncedComputer) error
	// Acknowledged is how far the computer to said it received each stream of
	// this one, which RecordAcknowledged keeps.
	Acknowledged(ctx context.Context, to string) (map[ChangeStream]int64, error)
	RecordAcknowledged(ctx context.Context, to string, positions map[ChangeStream]int64) error
	// RenumberChanges gives every change of stream a position after the one
	// given. The computer from received more than this database ever wrote, so
	// this one was restored from an older copy: what it lost is asked for
	// again, and what it writes now is not taken for something already sent.
	RenumberChanges(ctx context.Context, stream ChangeStream, after int64, from string) error
	// ReplaceInstallationID repairs a database copied from another computer,
	// which the user calls original: the files it holds become that
	// computer's, and it takes an id of its own. It returns how many files.
	// Faces found in them are dropped; the original still has them.
	ReplaceInstallationID(ctx context.Context, original string) (int, error)
	// ForgottenOnlyHere counts the events that stay forgotten here and that no
	// other computer hears of: those from before the database could sync, and
	// what ingest.retention erased.
	ForgottenOnlyHere(ctx context.Context) (int, error)
}

// SyncSecret names a key the database keeps for syncing. It is as private as
// the events next to it, which are what it protects on the way.
type SyncSecret string

const (
	// PackageKey encrypts the packages; the user takes it to each computer.
	PackageKey SyncSecret = "sync_package_key"
	// NetworkKey is this installation's on the local network. No other
	// computer has it, not even one whose database is a copy.
	NetworkKey SyncSecret = "sync_network_key"
)

// SyncSecrets keeps the keys of syncing.
type SyncSecrets interface {
	// SyncSecret is nil when there is none yet.
	SyncSecret(ctx context.Context, name SyncSecret) ([]byte, error)
	SetSyncSecret(ctx context.Context, name SyncSecret, secret []byte) error
}

// SyncStore is what a sync needs of the database.
type SyncStore interface {
	ChangeReader
	ChangeWriter
	ComputerIndex
	SyncSecrets
}
