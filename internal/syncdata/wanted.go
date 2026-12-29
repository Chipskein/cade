package syncdata

import (
	"context"

	"github.com/chipskein/cade/internal/storage"
)

// PositionsOf are the positions as they cross.
func PositionsOf(positions map[storage.ChangeStream]int64) []Position {
	var crossing []Position
	for stream, change := range positions {
		crossing = append(crossing, Position{Stream: stream, Change: change})
	}
	return crossing
}

// HearWanted takes note of how far the computer to received the streams of
// this one, for Sender.Send. A position this database never reached means it
// was restored from an older copy; its changes are numbered past it.
func HearWanted(ctx context.Context, store storage.SyncStore, to string, want []Position) (map[storage.ChangeStream]int64, error) {
	wanted := map[storage.ChangeStream]int64{}
	for _, position := range want {
		last, err := store.LastChange(ctx, position.Stream)
		if err != nil {
			return nil, err
		}
		if position.Change > last {
			if err := store.RenumberChanges(ctx, position.Stream, position.Change, to); err != nil {
				return nil, err
			}
		}
		wanted[position.Stream] = position.Change
	}
	return wanted, store.RecordAcknowledged(ctx, to, wanted)
}
