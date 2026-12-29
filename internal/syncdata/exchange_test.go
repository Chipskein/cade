package syncdata_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/storage/sqlitestore"
	"github.com/chipskein/cade/internal/syncdata"
	"github.com/chipskein/cade/internal/testcheck"
)

var (
	ctx        = context.Background()
	noon       = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	allSources = []event.Source{event.SourceGit, event.SourceTeams, event.SourceFile}
)

// computer is one of the user's, with a database of its own.
type computer struct {
	t     *testing.T
	store *sqlitestore.Store
	event.Computer
}

func newComputer(t *testing.T, name string) computer {
	t.Helper()
	store, err := sqlitestore.Open(ctx, filepath.Join(t.TempDir(), name+".db"))
	testcheck.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	id, err := store.InstallationID(ctx)
	testcheck.NoError(t, err)
	return computer{t: t, store: store, Computer: event.Computer{ID: id, Name: name}}
}

func (c computer) save(ev event.Event) {
	c.t.Helper()
	chunk := storage.Chunk{End: len(ev.Content), Vector: []float32{1, 0.5}}
	inserted, err := c.store.SaveEvent(ctx, ev, []storage.Chunk{chunk})
	testcheck.NoError(c.t, err)
	if !inserted {
		testcheck.NoError(c.t, c.store.UpdateEvent(ctx, ev, []storage.Chunk{chunk}))
	}
}

func (c computer) forget(uids ...string) {
	c.t.Helper()
	_, err := c.store.ForgetEvents(ctx, uids, nil)
	testcheck.NoError(c.t, err)
}

func (c computer) stored(uid string) (event.Event, bool) {
	c.t.Helper()
	ev, found, err := c.store.StoredEvent(ctx, uid)
	testcheck.NoError(c.t, err)
	return ev, found
}

// messagesFor is everything c sends to other from the positions other has.
func (c computer) messagesFor(other computer) []syncdata.Message {
	c.t.Helper()
	wanted, err := other.store.Received(ctx, c.ID)
	testcheck.NoError(c.t, err)
	return c.messagesAfter(other, wanted)
}

func (c computer) messagesAfter(other computer, wanted map[storage.ChangeStream]int64) []syncdata.Message {
	c.t.Helper()
	var messages []syncdata.Message
	_, err := syncdata.Sender{Store: c.store, Self: c.Computer, To: other.ID, Sources: allSources}.
		Send(ctx, wanted, func(message syncdata.Message) error { messages = append(messages, message); return nil })
	testcheck.NoError(c.t, err)
	return messages
}

func (c computer) receive(from computer, messages []syncdata.Message) (syncdata.Report, error) {
	importer := syncdata.Importer{Store: c.store, Self: c.ID, From: from.ID, Redact: true, KeepVectors: true}
	next := 0
	return importer.Import(ctx, func() (syncdata.Message, error) {
		if next == len(messages) {
			return syncdata.Message{}, errCut
		}
		next++
		return messages[next-1], nil
	})
}

var errCut = errors.New("the connection fell")

func (c computer) pullFrom(from computer) syncdata.Report {
	c.t.Helper()
	report, err := c.receive(from, from.messagesFor(c))
	testcheck.NoError(c.t, err)
	return report
}

func syncBoth(a, b computer) {
	b.pullFrom(a)
	a.pullFrom(b)
}

func note(path, text string, savedAt time.Time) event.Event {
	return event.Event{UID: event.StableID(event.SourceFile, path), Source: event.SourceFile, Timestamp: savedAt, Content: text,
		Metadata: event.File{Path: path, Size: int64(len(text)), ModifiedAt: savedAt}.Metadata()}
}

func message(id, text string, revision int) event.Event {
	return event.Event{UID: id, Source: event.SourceTeams, Timestamp: noon, Content: text,
		Metadata: event.Message{MessageID: id, Sender: "Ana", Text: text, Revision: fmt.Sprint(revision)}.Metadata()}
}

func commit(hash, text string) event.Event {
	return event.Event{UID: hash, Source: event.SourceGit, Timestamp: noon, Content: text, Metadata: event.Commit{Hash: hash}.Metadata()}
}

func TestTheSamePathOnTwoComputersIsTwoFiles(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	path := "/home/ana/notas.md"
	desktop.save(note(path, "do desktop", noon))
	notebook.save(note(path, "do notebook", noon))
	syncBoth(desktop, notebook)
	own, _ := desktop.stored(event.StableID(event.SourceFile, path))
	other, found := desktop.stored(event.ElsewhereUID(notebook.ID, own.UID))
	if own.Content != "do desktop" || !found || other.Content != "do notebook" || other.FilePlace() != "notebook:"+path {
		t.Fatalf("expected both files, got %q and %q at %q", own.Content, other.Content, other.FilePlace())
	}
	hits, err := desktop.store.SearchSimilar(ctx, storage.SimilarityQuery{Embedding: []float32{1, 0.5}, Limit: 5})
	if err != nil || len(hits) != 2 {
		t.Fatalf("expected both found by their vectors, got %+v (err %v)", hits, err)
	}
}

func TestTheSameCommitIsKeptOnce(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	desktop.save(commit("c1", "corrige"))
	notebook.save(commit("c1", "corrige"))
	if report := notebook.pullFrom(desktop); report.Stored != 0 || report.Known != 1 {
		t.Fatalf("expected a known commit, got %+v", report)
	}
	if again := notebook.pullFrom(desktop); again != (syncdata.Report{}) {
		t.Fatalf("expected nothing sent twice, got %+v", again)
	}
}

func TestWhatOneForgetsLeavesTheOther(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	file := note("/a.md", "segredo", noon)
	desktop.save(file)
	desktop.save(commit("c1", "senha"))
	stale := desktop.messagesFor(notebook)
	syncBoth(desktop, notebook)
	notebook.forget(event.ElsewhereUID(desktop.ID, file.UID), "c1")
	syncBoth(desktop, notebook)
	if _, found := desktop.stored(file.UID); found {
		t.Fatal("expected the file gone from its own computer")
	}
	if forgotten, _ := desktop.store.IsForgotten(ctx, file.UID); !forgotten {
		t.Fatal("expected ingestion kept from bringing the file back")
	}
	if report, err := notebook.receive(desktop, stale); err != nil || report.Stored != 0 {
		t.Fatalf("expected an old copy to bring nothing back, got %+v (err %v)", report, err)
	}
}

func TestAFileDeletedAndRestoredFollowsItsComputer(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	file := note("/notas/a.md", "a", noon)
	desktop.save(file)
	for _, present := range []bool{false, true} {
		_, err := desktop.store.MarkMissingFiles(ctx, "/notas", map[string]bool{"/notas/a.md": present}, noon)
		testcheck.NoError(t, err)
		notebook.pullFrom(desktop)
		copied, _ := notebook.stored(event.ElsewhereUID(desktop.ID, file.UID))
		if copied.File().RemovedAt.IsZero() != present {
			t.Fatalf("expected present=%v on the notebook, got %+v", present, copied.File())
		}
	}
}

// Some applications keep no revision of an edited message.
func TestAnEditWithoutARevisionReachesTheOther(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	edited := event.Event{UID: "m", Source: event.SourceTeams, Timestamp: noon, Metadata: event.Metadata{}}
	for _, text := range []string{"zebra", "abacate", "melancia"} {
		edited.Content = text
		desktop.save(edited)
		syncBoth(desktop, notebook)
		if copied, _ := notebook.stored("m"); copied.Content != text {
			t.Fatalf("expected %q on the notebook, got %q", text, copied.Content)
		}
	}
}

func TestAnInterruptedImportKeepsWholeBatchesAndGoesOn(t *testing.T) {
	desktop := newComputer(t, "desktop")
	for i := range 3 {
		desktop.save(commit(fmt.Sprintf("c%d", i), "x"))
		desktop.save(message(fmt.Sprintf("m%d", i), "y", 1))
	}
	total := len(desktop.messagesFor(newComputer(t, "any")))
	for cut := range total {
		notebook := newComputer(t, fmt.Sprintf("notebook%d", cut))
		_, err := notebook.receive(desktop, desktop.messagesFor(notebook)[:cut])
		if !errors.Is(err, errCut) {
			t.Fatalf("cut at %d: expected the cut reported, got %v", cut, err)
		}
		notebook.pullFrom(desktop)
		if len(contents(notebook)) != 6 {
			t.Fatalf("cut at %d: expected the 6 events after going on, got %v", cut, contents(notebook))
		}
	}
}

func TestAGapIsNotTakenForEverything(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	desktop.save(commit("c1", "primeiro"))
	last, err := desktop.store.LastChange(ctx, "git")
	testcheck.NoError(t, err)
	desktop.save(commit("c2", "segundo"))
	_, err = notebook.receive(desktop, desktop.messagesAfter(notebook, map[storage.ChangeStream]int64{"git": last}))
	testcheck.NoError(t, err)
	if notebook.pullFrom(desktop); len(contents(notebook)) != 2 {
		t.Fatalf("expected the lost change sent later, got %v", contents(notebook))
	}
}

// contents is what c answers with: the text and the removal of each event, by
// a name that is the same on every computer.
func contents(c computer) map[string]string {
	c.t.Helper()
	events, err := c.store.EventsBetween(ctx, time.Unix(0, 0), noon.AddDate(10, 0, 0))
	testcheck.NoError(c.t, err)
	found := map[string]string{}
	for _, ev := range events {
		key := ev.UID
		if ev.Source == event.SourceFile {
			owner := ev.Computer().ID
			if owner == "" {
				owner = c.ID
			}
			key = owner + ":" + ev.File().Path
		}
		found[key] = ev.Content + "|" + ev.File().RemovedAt.String()
	}
	return found
}

// Whatever each computer does, and in whatever order they sync, late and
// repeated messages included, all end with the same.
func TestEveryOrderOfSyncEndsTheSame(t *testing.T) {
	for seed := range int64(25) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			random := rand.New(rand.NewSource(seed))
			computers := []computer{newComputer(t, "a"), newComputer(t, "b"), newComputer(t, "c")}
			var late []func()
			for range 40 {
				one, other := computers[random.Intn(3)], computers[random.Intn(3)]
				switch random.Intn(3) {
				case 0, 1:
					act(random, one)
				case 2:
					if one.ID == other.ID {
						continue
					}
					sent := one.messagesFor(other)
					late = append(late, func() { _, err := other.receive(one, sent); testcheck.NoError(t, err) })
					late[random.Intn(len(late))]()
				}
			}
			for range 2 {
				syncBoth(computers[0], computers[1])
				syncBoth(computers[1], computers[2])
				syncBoth(computers[2], computers[0])
			}
			first := contents(computers[0])
			for _, c := range computers[1:] {
				if other := contents(c); !maps.Equal(first, other) {
					t.Fatalf("computers differ:\n%v\n%v", first, other)
				}
			}
			before := contents(computers[1])
			for _, repeat := range late {
				repeat()
			}
			if after := contents(computers[1]); !reflect.DeepEqual(before, after) {
				t.Fatalf("old messages changed what was there:\n%v\n%v", before, after)
			}
		})
	}
}

// act writes, edits or forgets something on c, as its user would.
func act(random *rand.Rand, c computer) {
	id := random.Intn(4)
	savedAt := noon.Add(time.Duration(random.Intn(50)) * time.Minute)
	switch random.Intn(5) {
	case 0:
		c.saveUnlessForgotten(note(fmt.Sprintf("/n/%d.md", id), fmt.Sprintf("texto %d", random.Intn(9)), savedAt))
	case 1:
		c.saveUnlessForgotten(message(fmt.Sprintf("m%d", id), fmt.Sprintf("oi %d", random.Intn(9)), random.Intn(4)))
	case 2:
		c.saveUnlessForgotten(commit(fmt.Sprintf("c%d", id), "commit"))
	case 3:
		_, err := c.store.MarkMissingFiles(ctx, "/n", map[string]bool{fmt.Sprintf("/n/%d.md", id): true}, savedAt)
		testcheck.NoError(c.t, err)
	case 4:
		if random.Intn(3) == 0 {
			c.forget(fmt.Sprintf("m%d", id), event.StableID(event.SourceFile, fmt.Sprintf("/n/%d.md", id)))
		}
	}
}

// saveUnlessForgotten writes what ingestion would.
func (c computer) saveUnlessForgotten(ev event.Event) {
	c.t.Helper()
	if forgotten, err := c.store.IsForgotten(ctx, ev.UID); err != nil || forgotten {
		return
	}
	if stored, found := c.stored(ev.UID); found && !ingest.Replaces(ev, stored) {
		return
	}
	c.save(ev)
}

func TestVectorsOfAnotherModelAreLeftToEmbedAgain(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	desktop.save(commit("c1", "corrige"))
	messages := desktop.messagesFor(notebook)
	next := 0
	importer := syncdata.Importer{Store: notebook.store, Self: notebook.ID, From: desktop.ID}
	_, err := importer.Import(ctx, func() (syncdata.Message, error) { next++; return messages[next-1], nil })
	testcheck.NoError(t, err)
	if waiting, _ := notebook.store.CountEventsWithoutEmbedding(ctx); waiting != 1 {
		t.Fatalf("expected the commit waiting for a vector, got %d", waiting)
	}
}

func TestImportMasksWhatThisComputerDoesNotKeep(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	token := "ghp_" + "abcdefghijklmnopqrstuvwxyz0123456789"
	desktop.save(commit("c1", "usa "+token))
	notebook.pullFrom(desktop)
	masked, _ := notebook.stored("c1")
	if strings.Contains(masked.Content, token) {
		t.Fatalf("expected the token masked, got %q", masked.Content)
	}
	if waiting, _ := notebook.store.CountEventsWithoutEmbedding(ctx); waiting != 1 {
		t.Fatalf("expected the vector of the unmasked text left out, got %d waiting", waiting)
	}
}

func TestTheSenderSaysWhyItStopped(t *testing.T) {
	desktop, notebook := newComputer(t, "desktop"), newComputer(t, "notebook")
	_, err := notebook.receive(desktop, []syncdata.Message{{Kind: syncdata.KindFailure, Failure: "disk full"}})
	var failure syncdata.SenderFailure
	if !errors.As(err, &failure) || failure != "disk full" {
		t.Fatalf("expected the sender's reason, got %v", err)
	}
}
