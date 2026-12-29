package event

import "testing"

func noteAt(path string) Event {
	return Event{UID: StableID(SourceFile, path), Source: SourceFile, Metadata: File{Path: path}.Metadata()}
}

func TestFileOfThisComputerIsNamedByItsPath(t *testing.T) {
	note := noteAt("/home/ana/notas.md")
	if note.IsFromElsewhere() || note.FileKey() != "/home/ana/notas.md" || note.FilePlace() != "/home/ana/notas.md" {
		t.Fatalf("expected a plain path, got key %q and place %q", note.FileKey(), note.FilePlace())
	}
}

func TestFileOfAnotherComputerCarriesItsComputer(t *testing.T) {
	here := noteAt("/home/ana/notas.md")
	there := here.OnComputer(Computer{ID: "9f2c", Name: "notebook"})
	if !there.IsFromElsewhere() || there.FileKey() != "9f2c:/home/ana/notas.md" || there.FilePlace() != "notebook:/home/ana/notas.md" {
		t.Fatalf("expected the computer in key and place, got %q and %q", there.FileKey(), there.FilePlace())
	}
	if here.IsFromElsewhere() {
		t.Fatal("OnComputer changed the event it was called on")
	}
	if back := there.OnComputer(Computer{}); back.IsFromElsewhere() || back.File().Path != here.File().Path {
		t.Fatalf("expected the file back on this computer, got %+v", back.Metadata)
	}
}

func TestComputerWithoutANameIsShownByItsID(t *testing.T) {
	if place := noteAt("/a").OnComputer(Computer{ID: "9f2c"}).FilePlace(); place != "9f2c:/a" {
		t.Fatalf("expected the id in place of the name, got %q", place)
	}
}

func TestElsewhereUIDTellsComputersApart(t *testing.T) {
	uid := StableID(SourceFile, "/home/ana/notas.md")
	desktop, notebook := ElsewhereUID("desktop", uid), ElsewhereUID("notebook", uid)
	if desktop == notebook || desktop == uid || desktop != ElsewhereUID("desktop", uid) {
		t.Fatalf("expected a stable UID per computer, got %q and %q for %q", desktop, notebook, uid)
	}
}

func TestEventWithoutAPathHasNoPlace(t *testing.T) {
	if place := (Event{}).OnComputer(Computer{ID: "9f2c"}).FilePlace(); place != "" {
		t.Fatalf("expected no place without a path, got %q", place)
	}
}
