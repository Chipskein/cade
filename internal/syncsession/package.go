package syncsession

import (
	"context"
	"io"
	"strings"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/syncdata"
)

// Pack writes what to lacks, as far as it last said, for Unpack to read there.
// The zero to is any computer, which gets everything. It returns how many
// events went in.
//
//	sent, err := side.Pack(ctx, file, event.Computer{ID: "9f2c…", Name: "notebook"})
func (s Side) Pack(ctx context.Context, out io.Writer, to event.Computer) (int, error) {
	talk, err := s.open(ctx, struct {
		io.Reader
		io.Writer
	}{strings.NewReader(""), out})
	if err != nil {
		return 0, err
	}
	defer talk.close()
	talk.result.With = to
	if talk.wanted, err = s.lacking(ctx, to); err != nil {
		return 0, err
	}
	// Want tells to how far its own changes got here, so its next package
	// has only what is new.
	for _, step := range []func() error{talk.sayHello, talk.sayWant, talk.send, talk.writer.Close} {
		if err := step(); err != nil {
			return 0, err
		}
	}
	return talk.result.Sent, nil
}

// lacking is where to stopped; one that never said gets everything.
func (s Side) lacking(ctx context.Context, to event.Computer) (map[storage.ChangeStream]int64, error) {
	acknowledged, err := s.Store.Acknowledged(ctx, to.ID)
	if err != nil || len(acknowledged) > 0 {
		return acknowledged, err
	}
	return map[storage.ChangeStream]int64{storage.EveryStream: storage.EverythingAgain}, nil
}

// Unpack stores what Pack wrote on another computer.
func (s Side) Unpack(ctx context.Context, in io.Reader) (Result, error) {
	talk, err := s.open(ctx, struct {
		io.Reader
		io.Writer
	}{in, io.Discard})
	if err != nil {
		return Result{}, err
	}
	defer talk.close()
	for _, step := range []func() error{talk.hearHello, talk.checkHello, talk.hearWantIfMine, talk.receive} {
		if err := step(); err != nil {
			return talk.result, err
		}
	}
	return talk.result, s.Store.RecordSync(ctx, talk.result.With, s.Now())
}

// hearWantIfMine takes note of what the other computer received, unless the
// package was made for a third one: the positions are then of its changes.
func (c *conversation) hearWantIfMine() error {
	if c.hello.For == c.Self.ID {
		return c.hearWant()
	}
	_, err := c.hear(syncdata.KindWant)
	return err
}
