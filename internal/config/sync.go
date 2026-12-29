package config

import (
	"fmt"
	"strings"

	"github.com/chipskein/cade/internal/event"
)

// SyncConfig says what `cade sync` takes to the user's other computers (#124).
type SyncConfig struct {
	// Sources are the ones whose events leave this computer. Empty, the
	// default, sends none: what leaves is for the user to choose.
	Sources []string `json:"sources"`
	// Faces sends and keeps the faces found in photos and who they are (#23),
	// which are biometric data of other people; both computers must have it on.
	Faces bool `json:"faces"`
	// ComputerName is how the other computers show this one; empty uses the
	// system's host name.
	ComputerName string `json:"computer_name"`
}

// EventSources are Sources as the events name them.
func (s SyncConfig) EventSources() []event.Source {
	sources := make([]event.Source, 0, len(s.Sources))
	for _, name := range s.Sources {
		sources = append(sources, event.Source(name))
	}
	return sources
}

// validate refuses what no source is called. Whether one exists is not known
// here: a saved schema is a source too.
func (s SyncConfig) validate() error {
	for _, name := range s.Sources {
		if name == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, `/\`) {
			return fmt.Errorf(`sync.sources has %q, expected source names such as "git" or "file"`, name)
		}
	}
	if strings.ContainsAny(s.ComputerName, "\r\n\t") {
		return fmt.Errorf("sync.computer_name is %q, expected one line of text", s.ComputerName)
	}
	return nil
}
