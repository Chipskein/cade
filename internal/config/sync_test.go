package config

import (
	"slices"
	"strings"
	"testing"

	"github.com/chipskein/cade/internal/event"
)

func TestNothingIsSyncedByDefault(t *testing.T) {
	if sources := Defaults().Sync.EventSources(); len(sources) != 0 {
		t.Fatalf("expected no source sent before the user chooses, got %v", sources)
	}
}

func TestSyncSourcesAreEventSources(t *testing.T) {
	got := SyncConfig{Sources: []string{"git", "slack"}}.EventSources()
	if want := []event.Source{event.SourceGit, "slack"}; !slices.Equal(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestSyncSettingsThatNameNothingAreRefused(t *testing.T) {
	cases := map[string]SyncConfig{
		"sync.sources":       {Sources: []string{"git", "/forgotten"}},
		`""`:                 {Sources: []string{""}},
		`" git"`:             {Sources: []string{" git"}},
		"sync.computer_name": {ComputerName: "two\nlines"},
	}
	for want, settings := range cases {
		cfg := Defaults()
		cfg.Sync = settings
		if err := cfg.validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("expected %+v refused naming %s, got %v", settings, want, err)
		}
	}
}
