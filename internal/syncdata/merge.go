package syncdata

import (
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/storage"
)

// storedCopy is what this computer has under the UID of an incoming event, how
// it got here, and who sends the incoming one.
type storedCopy struct {
	event event.Event
	storage.Receipt
	sender string
}

// wins reports whether incoming replaces the stored copy.
//
// Of a file, only its own computer knows: its latest word wins, and nothing
// another one sends replaces a file of this one. Of the rest, what the sender
// says now replaces what it said before, if nothing here touched it since.
//
// Between copies that came by different ways, the rule of ingestion decides,
// and between two texts it cannot tell apart, the text itself does. Neither
// depends on which came first, so every computer ends with the same one,
// whatever the order they sync in.
func wins(incoming storage.SyncedEvent, stored storedCopy) bool {
	if incoming.Event.Source == event.SourceFile {
		return incoming.Event.IsFromElsewhere() && incoming.Origin.Version > stored.FileVersion
	}
	if stored.From == stored.sender {
		return incoming.Change > stored.Change
	}
	forward, backward := ingest.Replaces(incoming.Event, stored.event), ingest.Replaces(stored.event, incoming.Event)
	if forward != backward {
		return forward
	}
	return incoming.Event.Content > stored.event.Content
}
