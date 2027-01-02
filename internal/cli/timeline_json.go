package cli

import (
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/provenance"
)

// timelineEntry is one event of `cade timeline --json`.
type timelineEntry struct {
	provenance.Reference
	// Anchor marks the event --around was asked about.
	Anchor bool `json:"anchor,omitempty"`
}

// timelineEntries references events in order; anchorUID is "" for a day
// listing. No events encode as [].
//
//	writeJSON(out, timelineEntries(near.Events, near.Anchor.UID))
func timelineEntries(events []event.Event, anchorUID string) []timelineEntry {
	entries := make([]timelineEntry, len(events))
	for i, reference := range eventReferences(events) {
		entries[i] = timelineEntry{Reference: reference, Anchor: reference.UID == anchorUID}
	}
	return entries
}
