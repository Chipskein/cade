package syncdata

import (
	"context"
	"errors"
	"fmt"

	"github.com/chipskein/cade/internal/face"
	"github.com/chipskein/cade/internal/privacy"
	"github.com/chipskein/cade/internal/storage"
)

// Importer stores the changes one computer sends.
type Importer struct {
	Store storage.ChangeWriter
	// Self is this installation's id, and From the sender's.
	Self string
	From string
	// Redact hides the secrets this computer does not keep, as ingestion does.
	Redact bool
	// KeepVectors is false when the sender's are of another embedding model.
	KeepVectors bool
	// FaceModel keeps the faces that arrive if this model found them: another
	// one's cannot be compared with them. Empty keeps none.
	FaceModel string
	// Progress, if set, hears the running totals.
	Progress func(Report)

	positions map[storage.ChangeStream]int64
	report    Report
}

// Report counts what one import did.
type Report struct {
	Stored int
	// Known events were already here, or lost to a newer version.
	Known     int
	Forgotten int
}

// errUnexpected means a message that has no place among the changes.
var errUnexpected = errors.New("unexpected sync message")

// SenderFailure is why the other computer stopped.
type SenderFailure string

func (f SenderFailure) Error() string { return "the other computer stopped: " + string(f) }

// Import stores the changes next returns until KindDone. Each position commits
// what led to it; an error leaves out only what came after the last one.
//
//	report, err := importer.Import(ctx, reader.Read)
func (i *Importer) Import(ctx context.Context, next func() (Message, error)) (Report, error) {
	var err error
	if i.positions, err = i.Store.Received(ctx, i.From); err != nil {
		return Report{}, err
	}
	i.report = Report{}
	importErr := i.importBatches(ctx, next)
	// What was forgotten leaves the disk even if the connection fell.
	return i.report, errors.Join(importErr, i.Store.FinishSync(context.WithoutCancel(ctx), i.report.Forgotten))
}

func (i *Importer) importBatches(ctx context.Context, next func() (Message, error)) error {
	for done := false; !done; {
		batch, err := i.Store.BeginSync(ctx)
		if err != nil {
			return err
		}
		before := i.report
		if done, err = i.importBatch(ctx, batch, next); err != nil {
			i.report = before
			return errors.Join(err, batch.Rollback())
		}
		if err := batch.Commit(); err != nil {
			return errors.Join(err, batch.Rollback())
		}
		if i.Progress != nil {
			i.Progress(i.report)
		}
	}
	return nil
}

// importBatch stores one batch; done means the sender has no more.
func (i *Importer) importBatch(ctx context.Context, batch storage.SyncBatch, next func() (Message, error)) (bool, error) {
	for {
		message, err := next()
		if err != nil {
			return false, fmt.Errorf("receive the changes: %w", err)
		}
		switch message.Kind {
		case KindEvent:
			err = i.storeEvent(ctx, batch, *message.Event)
		case KindForgotten:
			err = i.forget(ctx, batch, *message.Forgotten)
		case KindFaces:
			err = i.mergeFaces(ctx, batch, *message.Faces)
		case KindForgottenFace:
			_, err = batch.ForgetFace(ctx, storage.ForgottenFace{ImageSHA256: message.Gone.Image, Box: face.Box(message.Gone.Box)}, i.From)
		case KindPosition:
			return false, i.reach(ctx, batch, *message.Position)
		case KindDone:
			return true, nil
		case KindFailure:
			return false, SenderFailure(message.Failure)
		default:
			return false, fmt.Errorf("%w: %q among the changes", errUnexpected, message.Kind)
		}
		if err != nil {
			return false, err
		}
	}
}

// reach moves the position forward, never back and never over a gap: files can
// arrive twice, late, or not at all.
func (i *Importer) reach(ctx context.Context, batch storage.SyncBatch, position Position) error {
	current := storage.PositionIn(i.positions, position.Stream)
	if position.From > current || position.Change <= current {
		return nil
	}
	if position.Stream == storage.FacesStream && i.FaceModel == "" {
		// Not kept, so not received: turning sync.faces on brings them.
		return nil
	}
	i.positions[position.Stream] = position.Change
	return batch.SetReceived(ctx, i.From, position.Stream, position.Change)
}

func (i *Importer) storeEvent(ctx context.Context, batch storage.SyncBatch, record Record) error {
	incoming := i.prepared(record)
	uid := incoming.Event.UID
	forgotten, err := batch.IsForgotten(ctx, uid)
	if err != nil {
		return err
	}
	stored, found, err := batch.StoredEvent(ctx, uid)
	if err != nil {
		return err
	}
	receipt, err := batch.ReceiptOf(ctx, uid)
	if err != nil {
		return err
	}
	if forgotten || (found && !wins(incoming, storedCopy{event: stored, Receipt: receipt, sender: i.From})) {
		i.report.Known++
		return nil
	}
	i.report.Stored++
	return batch.SaveSynced(ctx, incoming, i.From)
}

// prepared is the record as this computer would have it, without the vectors
// it cannot use: of another model, or of a text it masked further.
func (i *Importer) prepared(record Record) storage.SyncedEvent {
	incoming := record.Synced(i.Self)
	received := incoming.Event.Content
	incoming.Event = privacy.Event(incoming.Event, i.Redact)
	for n, rep := range incoming.Representations {
		if i.Redact {
			incoming.Representations[n].Content = privacy.MetadataValue(rep.Content)
		}
	}
	if !i.KeepVectors || incoming.Event.Content != received {
		incoming.Chunks = nil
	}
	return incoming
}

func (i *Importer) mergeFaces(ctx context.Context, batch storage.SyncBatch, photo Photo) error {
	if photo.Model != i.FaceModel {
		return nil
	}
	_, err := batch.MergeFaces(ctx, photo.synced(), i.From)
	return err
}

func (i *Importer) forget(ctx context.Context, batch storage.SyncBatch, gone Forgotten) error {
	uid := LocalUID(i.Self, gone.Computer, gone.UID)
	erased, err := batch.ForgetSynced(ctx, uid, storage.ForgottenEvent(gone), i.From)
	if erased {
		i.report.Forgotten++
	}
	return err
}
