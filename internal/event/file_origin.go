package event

import "maps"

// Files are the one source whose identity is only valid on one computer:
// /home/ana/notas.md on two of them is two files (#124). A file of this
// computer keeps the UID made from its path; one that came from another by
// `cade sync` is told apart by that computer's installation id.
const (
	// ComputerKey is the installation id of the computer a file is on; a
	// file of this computer does not have it.
	ComputerKey = "computer"
	// ComputerNameKey is the name that computer had when the file came.
	ComputerNameKey = "computer_name"
)

// Computer is a cade installation other than this one.
type Computer struct {
	ID   string
	Name string
}

// Label is what the user calls the computer; its id when it has no name.
func (c Computer) Label() string {
	if c.Name == "" {
		return c.ID
	}
	return c.Name
}

// Computer is where the event's file is; the zero Computer means here.
func (e Event) Computer() Computer {
	return Computer{ID: e.Metadata[ComputerKey], Name: e.Metadata[ComputerNameKey]}
}

// IsFromElsewhere reports a file that is on another computer, which this one
// can neither open nor find missing.
func (e Event) IsFromElsewhere() bool {
	return e.Metadata[ComputerKey] != ""
}

// OnComputer is e as a file of computer, the rest of the metadata untouched;
// the zero Computer brings it back to this one.
//
//	ev.OnComputer(event.Computer{ID: "9f2c…", Name: "notebook"})
func (e Event) OnComputer(computer Computer) Event {
	metadata := Metadata{}
	maps.Copy(metadata, e.Metadata)
	delete(metadata, ComputerKey)
	delete(metadata, ComputerNameKey)
	if computer.ID != "" {
		metadata[ComputerKey], metadata[ComputerNameKey] = computer.ID, computer.Name
	}
	e.Metadata = metadata
	return e
}

// ElsewhereUID is the UID here of a file whose UID on its own computer is
// uid.
//
//	event.ElsewhereUID("9f2c…", event.StableID(event.SourceFile, "/home/ana/notas.md"))
func ElsewhereUID(computerID, uid string) string {
	return StableID(SourceFile, computerID, uid)
}

// FileKey identifies the event's file among those of every computer: its
// path, after the computer's id when it is not this one.
func (e Event) FileKey() string {
	path := e.File().Path
	if !e.IsFromElsewhere() || path == "" {
		return path
	}
	return e.Metadata[ComputerKey] + ":" + path
}

// FilePlace is the file's path as shown to the user, after the computer's
// name when it is not this one: "notebook:/home/ana/notas.md".
func (e Event) FilePlace() string {
	path := e.File().Path
	if !e.IsFromElsewhere() || path == "" {
		return path
	}
	return e.Computer().Label() + ":" + path
}
