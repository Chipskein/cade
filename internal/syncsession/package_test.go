package syncsession

import (
	"bytes"
	"testing"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/testcheck"
)

func packed(t *testing.T, from Side, to event.Computer) (content []byte, sent int) {
	t.Helper()
	var out bytes.Buffer
	sent, err := from.Pack(ctx, &out, to)
	testcheck.NoError(t, err)
	return out.Bytes(), sent
}

func unpacked(t *testing.T, at Side, content []byte) Result {
	t.Helper()
	result, err := at.Unpack(ctx, bytes.NewReader(content))
	testcheck.NoError(t, err)
	return result
}

func TestPackagesInTurnsCarryOnlyWhatIsNew(t *testing.T) {
	desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
	desktop.keep(t, "a", "b")
	notebook.keep(t, "c")
	first, sent := packed(t, desktop, event.Computer{})
	if result := unpacked(t, notebook, first); sent != 2 || result.Received.Stored != 2 || result.With.Name != "desktop" {
		t.Fatalf("expected everything in the first package, got %d and %+v", sent, result)
	}
	second, _ := packed(t, notebook, desktop.Self)
	if unpacked(t, desktop, second); desktop.count(t) != 3 {
		t.Fatalf("expected 3 events on the desktop, got %d", desktop.count(t))
	}
	desktop.keep(t, "d")
	third, sent := packed(t, desktop, notebook.Self)
	if unpacked(t, notebook, third); sent != 1 || notebook.count(t) != 4 {
		t.Fatalf("expected only the new event sent, got %d sent and %d there", sent, notebook.count(t))
	}
}

func TestAnOldPackageDoesNotBringBackWhatWasForgotten(t *testing.T) {
	desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
	desktop.keep(t, "a", "b")
	old, _ := packed(t, desktop, event.Computer{})
	unpacked(t, notebook, old)
	_, err := openedStore(notebook).ForgetEvents(ctx, []string{"a"}, nil)
	testcheck.NoError(t, err)
	if result := unpacked(t, notebook, old); result.Received.Stored != 0 || notebook.count(t) != 1 {
		t.Fatalf("expected the forgotten event to stay away, got %+v and %d", result.Received, notebook.count(t))
	}
}

func TestAPackageForAnotherComputerLeavesTheSkippedChangesToCome(t *testing.T) {
	desktop, notebook, third := newSide(t, "desktop"), newSide(t, "notebook"), newSide(t, "third")
	desktop.keep(t, "a")
	first, _ := packed(t, desktop, event.Computer{})
	unpacked(t, notebook, first)
	back, _ := packed(t, notebook, desktop.Self)
	unpacked(t, desktop, back)
	desktop.keep(t, "b")
	onlyNew, _ := packed(t, desktop, notebook.Self)
	unpacked(t, third, onlyNew)
	if called, _ := talk(third, desktop, neverFalls, neverFalls); called.err != nil || third.count(t) != 2 {
		t.Fatalf("expected the change it was not sent to come later, got %d (err %v)", third.count(t), called.err)
	}
}

func TestACutPackageIsNotTakenForAWholeOne(t *testing.T) {
	desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
	desktop.keep(t, "a")
	content, _ := packed(t, desktop, event.Computer{})
	if _, err := notebook.Unpack(ctx, bytes.NewReader(content[:len(content)/2])); err == nil {
		t.Fatal("expected the cut package to fail")
	}
}
