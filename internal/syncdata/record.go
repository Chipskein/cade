package syncdata

import (
	"unicode/utf8"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/representation"
	"github.com/chipskein/cade/internal/storage"
)

// RecordOf is synced ready to cross; sender names the files of the computer
// sending it, which its store keeps without a name.
//
//	record := syncdata.RecordOf(synced, event.Computer{ID: id, Name: "desktop"})
func RecordOf(synced storage.SyncedEvent, sender event.Computer) Record {
	ev := synced.Event.OnComputer(event.Computer{})
	record := Record{UID: ev.UID, Source: ev.Source, Change: synced.Change, OccurredAt: ev.Timestamp, Content: ev.Content, Metadata: ev.Metadata,
		Representations: representationsOf(synced), Chunks: chunksOf(synced)}
	if ev.Source == event.SourceFile {
		record.File = fileOriginOf(synced, sender)
		record.UID = record.File.UID
	}
	return record
}

func fileOriginOf(synced storage.SyncedEvent, sender event.Computer) *FileOrigin {
	origin := synced.Origin
	if origin.Computer.ID == sender.ID {
		origin.Computer.Name = sender.Name
	}
	file := &FileOrigin{Computer: origin.Computer.ID, ComputerName: origin.Computer.Name, UID: origin.UID, Version: origin.Version}
	for _, version := range synced.FileVersions {
		file.Edits = append(file.Edits, FileVersion{ModifiedAt: version.ModifiedAt, Size: version.Size})
	}
	return file
}

func representationsOf(synced storage.SyncedEvent) []Representation {
	var representations []Representation
	for _, rep := range synced.Representations {
		representations = append(representations, Representation{EntityType: rep.Owner.Type, EntityKey: rep.Owner.Key,
			Modality: rep.Modality, Kind: rep.Kind, Model: rep.Model, Revision: rep.Revision, Content: rep.Content})
	}
	return representations
}

// chunksOf leaves the vectors out of a text JSON would change: replacing its
// invalid bytes moves the offsets, so it is embedded again on arrival.
func chunksOf(synced storage.SyncedEvent) []Chunk {
	if !utf8.ValidString(synced.Event.Content) {
		return nil
	}
	var chunks []Chunk
	for _, chunk := range synced.Chunks {
		chunks = append(chunks, Chunk(chunk))
	}
	return chunks
}

// Synced is the record as the store of the computer self keeps it: a file of
// another computer under a UID of its own, one of self's under the UID it
// always had here.
func (r Record) Synced(self string) storage.SyncedEvent {
	ev := event.Event{UID: r.UID, Source: r.Source, Timestamp: r.OccurredAt, Content: r.Content, Metadata: r.Metadata}.OnComputer(event.Computer{})
	synced := storage.SyncedEvent{Event: ev, Change: r.Change}
	for _, rep := range r.Representations {
		synced.Representations = append(synced.Representations, rep.owned())
	}
	for _, chunk := range r.Chunks {
		synced.Chunks = append(synced.Chunks, storage.SyncedChunk(chunk))
	}
	if r.File != nil {
		r.File.apply(&synced, self)
	}
	return synced
}

func (r Representation) owned() storage.OwnedRepresentation {
	return storage.OwnedRepresentation{Owner: storage.EntityKey{Type: r.EntityType, Key: r.EntityKey},
		Representation: representation.Representation{Modality: r.Modality, Kind: r.Kind, Model: r.Model, Revision: r.Revision, Content: r.Content}}
}

func (f FileOrigin) apply(synced *storage.SyncedEvent, self string) {
	computer := event.Computer{ID: f.Computer, Name: f.ComputerName}
	synced.Origin = storage.FileOrigin{Computer: computer, UID: f.UID, Version: f.Version}
	synced.Event.UID = LocalUID(self, f.Computer, f.UID)
	if f.Computer == self {
		computer = event.Computer{}
	}
	synced.Event = synced.Event.OnComputer(computer)
	path := synced.Event.File().Path
	for _, edit := range f.Edits {
		synced.FileVersions = append(synced.FileVersions, storage.FileModification{Computer: computer, Path: path, ModifiedAt: edit.ModifiedAt, Size: edit.Size})
	}
}

// LocalUID is the UID, on the computer self, of the event another computer
// calls uid; computer is empty for an event that is not a file.
func LocalUID(self, computer, uid string) string {
	if computer == "" || computer == self {
		return uid
	}
	return event.ElsewhereUID(computer, uid)
}
