package syncdata

import (
	"context"
	"fmt"
	"slices"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

// changesPerBatch is how many changes the receiver commits at once: few enough
// that a connection that falls loses seconds, as in ingestion (#51).
const changesPerBatch = 200

// Sender writes the changes another computer lacks.
type Sender struct {
	Store storage.ChangeReader
	// Self is this installation, with the name the user gave it.
	Self event.Computer
	// To is the id of the computer receiving them.
	To string
	// Sources are the ones the user chose to share.
	Sources []event.Source
	// Faces sends the faces in the photos too, and who they are.
	Faces bool
	// Progress, if set, hears how many events were sent so far.
	Progress func(sent int)
}

// Send writes every change after the wanted positions, ending with KindDone,
// and returns how many events it sent. What the user forgot goes first, of
// every source: an event shared before must leave the other computer even if
// its source is no longer shared.
//
//	sent, err := sender.Send(ctx, wanted, writer.Write)
func (s Sender) Send(ctx context.Context, wanted map[storage.ChangeStream]int64, write func(Message) error) (int, error) {
	sent := 0
	for _, stream := range s.streams() {
		if err := s.sendStream(ctx, stream, storage.PositionIn(wanted, stream), write, &sent); err != nil {
			return sent, err
		}
	}
	return sent, write(Message{Kind: KindDone})
}

// streams puts the faces after the photos they are in, without which they
// would not be kept.
func (s Sender) streams() []storage.ChangeStream {
	streams := []storage.ChangeStream{storage.ForgottenStream, storage.ForgottenFacesStream}
	for _, source := range s.Sources {
		streams = append(streams, storage.StreamOf(source))
	}
	if s.Faces && slices.Contains(s.Sources, event.SourceFile) {
		streams = append(streams, storage.FacesStream)
	}
	return streams
}

func (s Sender) sendStream(ctx context.Context, stream storage.ChangeStream, from int64, write func(Message) error, sent *int) error {
	request := storage.ChangeRequest{Stream: stream, After: from, For: s.To, Limit: changesPerBatch, Again: from == storage.EverythingAgain}
	for {
		page, err := s.Store.Changes(ctx, request)
		if err != nil {
			return err
		}
		if err := s.sendPage(page, write); err != nil {
			return err
		}
		position := Position{Stream: stream, From: request.After, Change: page.Next}
		if err := write(Message{Kind: KindPosition, Position: &position}); err != nil {
			return fmt.Errorf("send the changes of %q: %w", stream, err)
		}
		*sent += len(page.Events)
		if s.Progress != nil {
			s.Progress(*sent)
		}
		if page.Done {
			return nil
		}
		request.After = page.Next
	}
}

func (s Sender) sendPage(page storage.ChangePage, write func(Message) error) error {
	for _, gone := range page.Forgotten {
		forgotten := Forgotten(gone)
		if err := write(Message{Kind: KindForgotten, Forgotten: &forgotten}); err != nil {
			return err
		}
	}
	for _, synced := range page.Events {
		record := RecordOf(synced, s.Self)
		if err := write(Message{Kind: KindEvent, Event: &record}); err != nil {
			return err
		}
	}
	return s.sendFaces(page, write)
}

func (s Sender) sendFaces(page storage.ChangePage, write func(Message) error) error {
	for _, gone := range page.ForgottenFaces {
		if err := write(Message{Kind: KindForgottenFace, Gone: &GoneFace{Image: gone.ImageSHA256, Box: Box(gone.Box)}}); err != nil {
			return err
		}
	}
	for _, photo := range page.Faces {
		crossing := photoOf(photo)
		if err := write(Message{Kind: KindFaces, Faces: &crossing}); err != nil {
			return err
		}
	}
	return nil
}
