package storage

import "context"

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
