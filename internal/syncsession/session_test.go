package syncsession

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/storage/sqlitestore"
	"github.com/chipskein/cade/internal/syncdata"
	"github.com/chipskein/cade/internal/testcheck"
)

var (
	ctx  = context.Background()
	noon = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
)

func openStore(t *testing.T, path string) *sqlitestore.Store {
	t.Helper()
	store, err := sqlitestore.Open(ctx, path)
	testcheck.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	return store
}

func newSide(t *testing.T, name string) Side {
	t.Helper()
	return sideOf(t, name, openStore(t, filepath.Join(t.TempDir(), name+".db")))
}

func sideOf(t *testing.T, name string, store *sqlitestore.Store) Side {
	t.Helper()
	id, err := store.InstallationID(ctx)
	testcheck.NoError(t, err)
	return Side{Store: store, Self: event.Computer{ID: id, Name: name}, Sources: []event.Source{event.SourceGit}, EmbeddingModel: "m",
		Redact: true, Now: func() time.Time { return noon }}
}

func openedStore(s Side) *sqlitestore.Store { return s.Store.(*sqlitestore.Store) }

func (s Side) keep(t *testing.T, uids ...string) {
	t.Helper()
	for _, uid := range uids {
		_, err := openedStore(s).SaveEvent(ctx, event.Event{UID: uid, Source: event.SourceGit, Timestamp: noon, Content: "commit " + uid, Metadata: event.Metadata{}}, nil)
		testcheck.NoError(t, err)
	}
}

func (s Side) count(t *testing.T) int {
	t.Helper()
	events, err := openedStore(s).EventsBetween(ctx, noon, noon.Add(time.Hour))
	testcheck.NoError(t, err)
	return len(events)
}

// FakeWire is one end of a connection in memory; it falls after Limit writes,
// when that is not negative.
type FakeWire struct {
	io.Reader
	out   *io.PipeWriter
	Limit int
}

func (w *FakeWire) Write(p []byte) (int, error) {
	if w.Limit == 0 {
		w.out.Close()
		return 0, io.ErrClosedPipe
	}
	w.Limit--
	return w.out.Write(p)
}

type outcome struct {
	result Result
	err    error
}

// talk syncs caller with answerer; the caller's connection falls after limit
// writes, and the answerer's after answerLimit.
func talk(caller, answerer Side, limit, answerLimit int) (called, answered outcome) {
	toAnswerer, fromCaller := io.Pipe()
	toCaller, fromAnswerer := io.Pipe()
	done := make(chan outcome)
	go func() {
		result, err := answerer.Answer(ctx, &FakeWire{Reader: toAnswerer, out: fromAnswerer, Limit: answerLimit})
		fromAnswerer.Close()
		toAnswerer.Close()
		done <- outcome{result, err}
	}()
	result, err := caller.Call(ctx, &FakeWire{Reader: toCaller, out: fromCaller, Limit: limit})
	fromCaller.Close()
	toCaller.Close()
	return outcome{result, err}, <-done
}

const neverFalls = -1

func TestBothSidesEndWithEverything(t *testing.T) {
	desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
	desktop.keep(t, "a", "b")
	notebook.keep(t, "b", "c")
	called, answered := talk(desktop, notebook, neverFalls, neverFalls)
	if called.err != nil || answered.err != nil || desktop.count(t) != 3 || notebook.count(t) != 3 {
		t.Fatalf("expected 3 events on each side, got %d and %d (%v, %v)", desktop.count(t), notebook.count(t), called.err, answered.err)
	}
	if called.result.With.Name != "notebook" || called.result.Received.Stored != 1 || called.result.Sent != 2 {
		t.Fatalf("expected what crossed reported, got %+v", called.result)
	}
	computers, err := notebook.Store.Computers(ctx)
	if err != nil || len(computers) != 1 || computers[0].Name != "desktop" || !computers[0].LastSyncAt.Equal(noon) {
		t.Fatalf("expected the desktop remembered, got %+v (err %v)", computers, err)
	}
	again, _ := talk(desktop, notebook, neverFalls, neverFalls)
	if again.err != nil || again.result.Sent != 0 || again.result.Received != (syncdata.Report{}) {
		t.Fatalf("expected nothing left to send, got %+v (err %v)", again.result, again.err)
	}
}

func TestAConnectionThatFallsAnywhereLeavesTheNextSyncToFinish(t *testing.T) {
	const mostWrites = 12
	for writes := range mostWrites {
		for _, falls := range [][2]int{{writes, neverFalls}, {neverFalls, writes}} {
			t.Run(fmt.Sprint(falls), func(t *testing.T) {
				t.Parallel()
				desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
				desktop.keep(t, "a", "b")
				notebook.keep(t, "c")
				if called, answered := talk(desktop, notebook, falls[0], falls[1]); called.err == nil && answered.err == nil {
					return
				} else if called.err == nil && !errors.Is(answered.err, ErrConnectionLost) {
					t.Fatalf("expected a lost connection, got %v", answered.err)
				}
				called, answered := talk(desktop, notebook, neverFalls, neverFalls)
				if called.err != nil || answered.err != nil || desktop.count(t) != 3 || notebook.count(t) != 3 {
					t.Fatalf("expected the next sync to finish, got %d and %d (%v, %v)", desktop.count(t), notebook.count(t), called.err, answered.err)
				}
			})
		}
	}
}

func TestACopiedDatabaseIsRefused(t *testing.T) {
	desktop := newSide(t, "desktop")
	copied := newSide(t, "notebook")
	copied.Self.ID = desktop.Self.ID
	called, answered := talk(desktop, copied, neverFalls, neverFalls)
	if !errors.Is(called.err, ErrSameInstallation) || !errors.Is(answered.err, ErrSameInstallation) {
		t.Fatalf("expected both sides to refuse, got %v and %v", called.err, answered.err)
	}
}

func TestOnlyTheExpectedComputerIsAccepted(t *testing.T) {
	desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
	desktop.Expected = "someone-else"
	if called, _ := talk(desktop, notebook, neverFalls, neverFalls); !errors.Is(called.err, ErrUnexpectedComputer) {
		t.Fatalf("expected the wrong computer refused, got %v", called.err)
	}
}

func TestANewerFormatIsRefusedBeforeAnythingIsStored(t *testing.T) {
	desktop := newSide(t, "desktop")
	toDesktop, fromFuture := io.Pipe()
	go func() {
		writer, _ := syncdata.NewWriter(fromFuture)
		_ = writer.Write(syncdata.Message{Kind: syncdata.KindHello, Hello: &syncdata.Hello{Format: syncdata.FormatVersion + 1, Computer: "x", Name: "futuro"}})
		_ = writer.Flush()
	}()
	_, err := desktop.Call(ctx, struct {
		io.Reader
		io.Writer
	}{toDesktop, io.Discard})
	var newer NewerFormatError
	if !errors.As(err, &newer) || newer.Format != syncdata.FormatVersion+1 || newer.Computer.Name != "futuro" {
		t.Fatalf("expected the newer format named, got %v", err)
	}
}

func TestADatabaseRestoredFromACopyRecoversWhatItLost(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "desktop.db")
	store := openStore(t, path)
	desktop, notebook := sideOf(t, "desktop", store), newSide(t, "notebook")
	desktop.keep(t, "a")
	testcheck.NoError(t, store.Close())
	older, err := os.ReadFile(path)
	testcheck.NoError(t, err)
	desktop.Store = openStore(t, path)
	desktop.keep(t, "b", "c", "d")
	called, _ := talk(desktop, notebook, neverFalls, neverFalls)
	testcheck.NoError(t, called.err)

	restored := filepath.Join(dir, "restored.db")
	testcheck.NoError(t, os.WriteFile(restored, older, 0o600))
	desktop.Store = openStore(t, restored)
	desktop.keep(t, "e")
	for range 2 {
		called, answered := talk(desktop, notebook, neverFalls, neverFalls)
		testcheck.NoError(t, errors.Join(called.err, answered.err))
	}
	if desktop.count(t) != 5 || notebook.count(t) != 5 {
		t.Fatalf("expected 5 events on both, got %d and %d", desktop.count(t), notebook.count(t))
	}
}

func TestFullAsksForEverythingAgain(t *testing.T) {
	desktop, notebook := newSide(t, "desktop"), newSide(t, "notebook")
	notebook.keep(t, "a", "b")
	called, _ := talk(desktop, notebook, neverFalls, neverFalls)
	testcheck.NoError(t, called.err)
	desktop.Full = true
	called, _ = talk(desktop, notebook, neverFalls, neverFalls)
	if called.err != nil || called.result.Received.Known != 2 {
		t.Fatalf("expected both events sent again, got %+v (err %v)", called.result.Received, called.err)
	}
}

func TestARefusalSaysWhy(t *testing.T) {
	desktop := newSide(t, "desktop")
	var refusal bytes.Buffer
	testcheck.NoError(t, Refuse(&refusal, "an ingestion is running"))
	_, err := desktop.Call(ctx, struct {
		io.Reader
		io.Writer
	}{&refusal, io.Discard})
	if !errors.Is(err, syncdata.SenderFailure("an ingestion is running")) {
		t.Fatalf("expected the reason, got %v", err)
	}
}
