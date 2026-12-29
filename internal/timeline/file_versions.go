package timeline

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage"
)

// A file is one event dated at its latest version; its earlier edits live
// only in the file history. withFileVersions puts each of those edits back
// in the timeline, so "o que editei ontem?" still sees them.
func (l Lister) withFileVersions(ctx context.Context, days DayRange, events []event.Event) ([]event.Event, error) {
	modifications, err := l.store.FileModificationsBetween(ctx, days.Start(), days.End())
	if err != nil {
		return nil, fmt.Errorf("load file edits for %s: %w", days, err)
	}
	stored := map[string]bool{}
	for _, ev := range events {
		if ev.Source == event.SourceFile {
			stored[versionKey(ev.FileKey(), ev.Timestamp)] = true
		}
	}
	for _, modification := range modifications {
		version := versionEvent(modification)
		if !stored[versionKey(version.FileKey(), modification.ModifiedAt)] {
			events = append(events, version)
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Timestamp.Before(events[j].Timestamp) })
	return events, nil
}

func versionKey(fileKey string, modifiedAt time.Time) string {
	return fmt.Sprintf("%s@%d", fileKey, modifiedAt.UnixMilli())
}

// versionEvent is a timeline entry for an earlier version: the path only,
// since the text of past versions is not kept.
func versionEvent(modification storage.FileModification) event.Event {
	file := event.File{Path: modification.Path, Size: modification.Size, ModifiedAt: modification.ModifiedAt}
	version := event.Event{Source: event.SourceFile, Timestamp: modification.ModifiedAt, Content: filepath.Base(modification.Path), Metadata: file.Metadata()}.
		OnComputer(modification.Computer)
	version.UID = "file-version:" + versionKey(version.FileKey(), modification.ModifiedAt)
	return version
}
