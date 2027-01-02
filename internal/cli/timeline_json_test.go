package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
)

func decodeTimeline(t *testing.T, stdout string) []timelineEntry {
	t.Helper()
	var entries []timelineEntry
	if err := json.Unmarshal([]byte(stdout), &entries); err != nil {
		t.Fatalf("expected a JSON array on stdout, got %v:\n%s", err, stdout)
	}
	return entries
}

func entryUIDs(entries []timelineEntry) string {
	var uids []string
	for _, entry := range entries {
		uids = append(uids, entry.UID)
	}
	return strings.Join(uids, ",")
}

func TestTimelineEntriesMarkOnlyTheAnchor(t *testing.T) {
	entries := timelineEntries([]event.Event{visitAt("a", cliNow), visitAt("b", cliNow)}, "b")
	if len(entries) != 2 || entries[0].Anchor || !entries[1].Anchor || entries[1].Locator != "https://example.com/b" {
		t.Fatalf("unexpected entries %+v", entries)
	}
}

func TestTimelineJSONAppliesTheTextFilters(t *testing.T) {
	world := newFakeWorld()
	at := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	world.store.Events = []event.Event{commitBy("a", "Eu", event.AuthorshipMine), commitBy("b", "Rui", event.AuthorshipOther), visitAt("v", at)}
	for want, args := range map[string][]string{
		"a,v":   {"timeline", "--json", "ontem"},
		"a,b,v": {"timeline", "--json", "--all-authors", "ontem"},
		"v":     {"timeline", "ontem", "--json", "--source", "browser"},
	} {
		code, stdout, stderr := world.run(args...)
		if got := entryUIDs(decodeTimeline(t, stdout)); code != 0 || got != want || strings.Contains(stdout, `"anchor"`) {
			t.Errorf("%q: got %d %q (%s), want %q", args, code, got, stderr, want)
		}
	}
}

func TestTimelineJSONWithoutEventsIsAnEmptyArray(t *testing.T) {
	code, stdout, _ := newFakeWorld().run("timeline", "--json", "2026-01-01")
	if code != 0 || strings.TrimSpace(stdout) != "[]" {
		t.Fatalf("expected [], got %d %q", code, stdout)
	}
}

func TestTimelineAroundJSONMarksTheAnchor(t *testing.T) {
	world := newFakeWorld()
	anchor := commitBy("rui", "Rui", event.AuthorshipOther)
	world.store.Events = []event.Event{visitAt("antes", anchor.Timestamp.Add(-15*time.Minute)), anchor,
		visitAt("longe", anchor.Timestamp.Add(5*time.Hour))}
	_, stdout, stderr := world.run("timeline", "--json", "--around", "rui")
	entries := decodeTimeline(t, stdout)
	if entryUIDs(entries) != "antes,rui" || entries[0].Anchor || !entries[1].Anchor {
		t.Fatalf("unexpected entries %+v (%s)", entries, stderr)
	}
	if _, wide, _ := world.run("timeline", "--json", "--around", "rui", "--window", "6h"); entryUIDs(decodeTimeline(t, wide)) != "antes,rui,longe" {
		t.Fatalf("expected a 6h window to reach the later page, got %s", wide)
	}
}
