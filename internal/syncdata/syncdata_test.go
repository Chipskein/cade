package syncdata

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/representation"
	"github.com/chipskein/cade/internal/storage"
	"github.com/chipskein/cade/internal/testcheck"
)

var noon = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

// syncedImage is a described image of the desktop, as its store gives it.
func syncedImage() storage.SyncedEvent {
	path := "/fotos/gato.png"
	uid := event.StableID(event.SourceFile, path)
	return storage.SyncedEvent{
		Event: event.Event{UID: uid, Source: event.SourceFile, Timestamp: noon, Content: "gato.png\nImagem: um gato",
			Metadata: event.File{Path: path, Size: 9, ModifiedAt: noon}.Metadata()},
		Origin: storage.FileOrigin{Computer: event.Computer{ID: "desktop-id"}, UID: uid, Version: 7},
		Representations: []storage.OwnedRepresentation{{Owner: storage.EntityKey{Type: entity.TypeImage, Key: "ab"},
			Representation: representation.Representation{Modality: representation.ModalityText, Kind: representation.KindDescription, Model: "m", Revision: 2, Content: "um gato"}}},
		FileVersions: []storage.FileModification{{Path: path, ModifiedAt: noon, Size: 9}},
		Chunks:       []storage.SyncedChunk{{End: 8, Vector: []byte{127, 0x80}}},
	}
}

var desktop = event.Computer{ID: "desktop-id", Name: "desktop"}

func roundTrip(t *testing.T, messages ...Message) []Message {
	t.Helper()
	var crossed bytes.Buffer
	writer, err := NewWriter(&crossed)
	testcheck.NoError(t, err)
	for _, message := range messages {
		testcheck.NoError(t, writer.Write(message))
	}
	testcheck.NoError(t, writer.Close())
	reader, err := NewReader(&crossed)
	testcheck.NoError(t, err)
	defer reader.Close()
	var read []Message
	for {
		message, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return read
		}
		testcheck.NoError(t, err)
		read = append(read, message)
	}
}

func TestAFileArrivesUnderItsComputer(t *testing.T) {
	record := RecordOf(syncedImage(), desktop)
	arrived := roundTrip(t, Message{Kind: KindEvent, Event: &record})[0].Event.Synced("notebook-id")
	sent := syncedImage()
	if arrived.Event.UID != event.ElsewhereUID("desktop-id", sent.Event.UID) || arrived.Event.FilePlace() != "desktop:/fotos/gato.png" {
		t.Fatalf("expected a file of the desktop, got %q at %q", arrived.Event.UID, arrived.Event.FilePlace())
	}
	if !reflect.DeepEqual(arrived.Representations, sent.Representations) || !reflect.DeepEqual(arrived.Chunks, sent.Chunks) {
		t.Fatalf("expected what was derived unchanged, got %+v", arrived)
	}
	if len(arrived.FileVersions) != 1 || arrived.FileVersions[0].Computer != desktop || arrived.Origin.Version != 7 {
		t.Fatalf("expected its edits and version, got %+v", arrived)
	}
}

func TestAFileComesBackToItsComputerAsItWas(t *testing.T) {
	record := RecordOf(syncedImage(), desktop)
	relayed := RecordOf(record.Synced("notebook-id"), event.Computer{ID: "notebook-id", Name: "notebook"})
	home := relayed.Synced("desktop-id")
	if !reflect.DeepEqual(home.Event, syncedImage().Event) || relayed.File.ComputerName != "desktop" {
		t.Fatalf("expected the file under its own UID and no computer, got %+v", home.Event)
	}
}

func TestOtherSourcesKeepTheirUID(t *testing.T) {
	commit := storage.SyncedEvent{Event: event.Event{UID: "c", Source: event.SourceGit, Timestamp: noon, Content: "x", Metadata: event.Metadata{}}}
	record := RecordOf(commit, desktop)
	if arrived := record.Synced("notebook-id"); arrived.Event.UID != "c" || record.File != nil {
		t.Fatalf("expected the same UID everywhere, got %+v", arrived.Event)
	}
}

func TestInvalidTextCrossesWithoutItsVectors(t *testing.T) {
	synced := syncedImage()
	synced.Event.Content = "gato\xff.png"
	if record := RecordOf(synced, desktop); len(record.Chunks) != 0 {
		t.Fatalf("expected no chunks for a text JSON changes, got %+v", record.Chunks)
	}
}

// A conversation waits for each answer: a flushed message must arrive before
// the next one is written.
func TestAFlushedMessageArrivesAtOnce(t *testing.T) {
	in, out := io.Pipe()
	writer, err := NewWriter(out)
	testcheck.NoError(t, err)
	arrived := make(chan Message)
	go func() {
		defer close(arrived)
		reader, err := NewReader(in)
		if err != nil {
			return
		}
		for message, err := reader.Read(); err == nil; message, err = reader.Read() {
			arrived <- message
		}
	}()
	for _, stream := range []storage.ChangeStream{"git", "teams"} {
		testcheck.NoError(t, writer.Write(Message{Kind: KindPosition, Position: &Position{Stream: stream}}))
		testcheck.NoError(t, writer.Flush())
		select {
		case message := <-arrived:
			if message.Position.Stream != stream {
				t.Fatalf("expected %q, got %+v", stream, message)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("the message about %q never arrived", stream)
		}
	}
	out.Close()
}

func TestReaderRefusesWhatIsNotWhole(t *testing.T) {
	bad := RecordOf(syncedImage(), desktop)
	bad.Chunks = []Chunk{{Start: 5, End: 2, Vector: []byte{1}}}
	cases := map[string]Message{
		"event without content":      {Kind: KindEvent},
		"offsets out of the text":    {Kind: KindEvent, Event: &bad},
		"file without its computer":  {Kind: KindEvent, Event: &Record{UID: "a", Source: event.SourceFile}},
		"hello without introduction": {Kind: KindHello},
		"position without stream":    {Kind: KindPosition, Position: &Position{}},
	}
	for name, message := range cases {
		var crossed bytes.Buffer
		writer, _ := NewWriter(&crossed)
		testcheck.NoError(t, writer.Write(message))
		testcheck.NoError(t, writer.Close())
		reader, _ := NewReader(&crossed)
		if _, err := reader.Read(); !errors.Is(err, errIncomplete) {
			t.Errorf("%s: expected errIncomplete, got %v", name, err)
		}
	}
}

func TestReaderRefusesATruncatedStream(t *testing.T) {
	var crossed bytes.Buffer
	writer, _ := NewWriter(&crossed)
	testcheck.NoError(t, writer.Write(Message{Kind: KindFailure, Failure: strings.Repeat("abc", 100)}))
	testcheck.NoError(t, writer.Close())
	reader, _ := NewReader(bytes.NewReader(crossed.Bytes()[:crossed.Len()-8]))
	if _, err := reader.Read(); err == nil || errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected a truncated stream refused, got %v", err)
	}
}

func FuzzReader(f *testing.F) {
	var crossed bytes.Buffer
	writer, _ := NewWriter(&crossed)
	record := RecordOf(syncedImage(), desktop)
	_ = writer.Write(Message{Kind: KindEvent, Event: &record})
	_ = writer.Close()
	f.Add(crossed.Bytes())
	f.Add([]byte("not compressed"))
	f.Fuzz(func(t *testing.T, raw []byte) {
		reader, err := NewReader(bytes.NewReader(raw))
		if err != nil {
			return
		}
		defer reader.Close()
		for message, err := reader.Read(); err == nil; message, err = reader.Read() {
			if message.Event != nil && message.Kind == KindEvent {
				message.Event.Synced("notebook-id")
			}
		}
	})
}
