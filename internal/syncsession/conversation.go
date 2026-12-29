package syncsession

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/syncdata"
)

// conversation is one sync under way.
type conversation struct {
	Side
	ctx    context.Context
	reader *syncdata.Reader
	writer *syncdata.Writer
	hello  syncdata.Hello                 // from the other side
	wanted map[storage.ChangeStream]int64 // by the other side
	result Result
}

func (s Side) open(ctx context.Context, connection io.ReadWriter) (*conversation, error) {
	reader, err := syncdata.NewReader(connection)
	if err != nil {
		return nil, err
	}
	writer, err := syncdata.NewWriter(connection)
	if err != nil {
		reader.Close()
		return nil, err
	}
	return &conversation{Side: s, ctx: ctx, reader: reader, writer: writer}, nil
}

func (c *conversation) close() { c.reader.Close() }

func (c *conversation) say(message syncdata.Message) error {
	return errors.Join(c.writer.Write(message), c.writer.Flush())
}

// hear reads the next message, which must be of kind.
func (c *conversation) hear(kind syncdata.Kind) (syncdata.Message, error) {
	message, err := c.reader.Read()
	if err != nil {
		return syncdata.Message{}, fmt.Errorf("wait for %q from the other computer: %w", kind, err)
	}
	if message.Kind == syncdata.KindFailure {
		return syncdata.Message{}, syncdata.SenderFailure(message.Failure)
	}
	if message.Kind != kind {
		return syncdata.Message{}, fmt.Errorf("the other computer said %q, expected %q", message.Kind, kind)
	}
	return message, nil
}

func (c *conversation) sayHello() error {
	return c.say(syncdata.Message{Kind: syncdata.KindHello, Hello: &syncdata.Hello{Format: syncdata.FormatVersion,
		Computer: c.Self.ID, Name: c.Self.Name, For: c.result.With.ID, EmbeddingModel: c.EmbeddingModel}})
}

func (c *conversation) hearHello() error {
	message, err := c.hear(syncdata.KindHello)
	if err != nil {
		return err
	}
	c.hello = *message.Hello
	c.result.With = event.Computer{ID: c.hello.Computer, Name: c.hello.Name}
	c.result.OtherModel = c.hello.EmbeddingModel != c.EmbeddingModel
	return nil
}

func (c *conversation) checkHello() error {
	hello := c.hello
	switch {
	case hello.Format > syncdata.FormatVersion:
		return NewerFormatError{Computer: c.result.With, Format: hello.Format}
	case hello.Computer == "":
		return errors.New("the other computer did not say its installation id")
	case hello.Computer == c.Self.ID:
		return ErrSameInstallation
	case c.Expected != "" && hello.Computer != c.Expected:
		return fmt.Errorf("%w: %q, expected %q", ErrUnexpectedComputer, hello.Computer, c.Expected)
	}
	return nil
}

func (c *conversation) sayWant() error {
	received, err := c.Store.Received(c.ctx, c.result.With.ID)
	if err != nil {
		return err
	}
	if c.Full {
		received = map[storage.ChangeStream]int64{storage.EveryStream: storage.EverythingAgain}
	}
	return c.say(syncdata.Message{Kind: syncdata.KindWant, Want: syncdata.PositionsOf(received)})
}

func (c *conversation) hearWant() error {
	message, err := c.hear(syncdata.KindWant)
	if err != nil {
		return err
	}
	c.wanted, err = syncdata.HearWanted(c.ctx, c.Store, c.result.With.ID, message.Want)
	return err
}

func (c *conversation) receive() error {
	importer := syncdata.Importer{Store: c.Store, Self: c.Self.ID, From: c.result.With.ID, Redact: c.Redact, FaceModel: c.FaceModel, KeepVectors: !c.result.OtherModel,
		Progress: func(report syncdata.Report) { c.result.Received = report; c.watch() }}
	report, err := importer.Import(c.ctx, c.reader.Read)
	c.result.Received = report
	return err
}

func (c *conversation) send() error {
	sender := syncdata.Sender{Store: c.Store, Self: c.Self, To: c.result.With.ID, Sources: c.Sources, Faces: c.FaceModel != "",
		Progress: func(sent int) { c.result.Sent = sent; c.watch() }}
	if _, err := sender.Send(c.ctx, c.wanted, c.writer.Write); err != nil {
		// The other side is reading, so it can hear why.
		return errors.Join(err, c.say(syncdata.Message{Kind: syncdata.KindFailure, Failure: err.Error()}))
	}
	return c.writer.Flush()
}

func (c *conversation) sayDone() error { return c.say(syncdata.Message{Kind: syncdata.KindDone}) }

// hearDone waits until the other side stored what it was sent: only then is
// the sync complete.
func (c *conversation) hearDone() error {
	_, err := c.hear(syncdata.KindDone)
	return err
}

func (c *conversation) watch() {
	if c.Watch != nil {
		c.Watch(c.result.Progress)
	}
}
