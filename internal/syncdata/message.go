// Package syncdata is what two cade installations of the same person say to
// each other (#124): JSON messages, one per line, compressed. It is the same
// whether they talk over SSH, over the local network, or leave each other
// files, so every way of syncing merges by the same rules.
package syncdata

import (
	"time"

	"github.com/chipskein/cade/internal/entity"
	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/representation"
	"github.com/chipskein/cade/internal/storage"
)

// FormatVersion grows when an older cade would misread what this one writes.
const FormatVersion = 1

// Kind says what a message is, and which of its fields is set.
type Kind string

const (
	// KindHello opens the conversation, from both sides.
	KindHello Kind = "hello"
	// KindWant says how far the sender received each of the other's streams.
	KindWant Kind = "want"
	// KindEvent and KindForgotten carry one change.
	KindEvent     Kind = "event"
	KindForgotten Kind = "forgotten"
	// KindFaces is a photo and the faces in it, and KindForgottenFace one to
	// erase.
	KindFaces         Kind = "faces"
	KindForgottenFace Kind = "forgotten_face"
	// KindPosition follows the changes that lead to it: once they are stored,
	// the receiver has everything up to there.
	KindPosition Kind = "position"
	// KindDone ends the changes of one side.
	KindDone Kind = "done"
	// KindFailure says why the sender gave up.
	KindFailure Kind = "failure"
)

// Message is one line.
type Message struct {
	Kind      Kind       `json:"kind"`
	Hello     *Hello     `json:"hello,omitempty"`
	Want      []Position `json:"want,omitempty"`
	Event     *Record    `json:"event,omitempty"`
	Forgotten *Forgotten `json:"forgotten,omitempty"`
	Faces     *Photo     `json:"faces,omitempty"`
	Gone      *GoneFace  `json:"forgotten_face,omitempty"`
	Position  *Position  `json:"position,omitempty"`
	Failure   string     `json:"failure,omitempty"`
}

// Hello introduces an installation.
type Hello struct {
	Format   int    `json:"format"`
	Computer string `json:"computer"`
	Name     string `json:"name"`
	// For is the id of the computer a package is made for, if one was chosen.
	For string `json:"for,omitempty"`
	// EmbeddingModel made the vectors; those of another model are useless.
	EmbeddingModel string `json:"embedding_model"`
}

// Position is a place in one of a computer's streams of changes. From is where
// the changes leading to it start, so a receiver that lacks what comes before
// does not take them for all there is.
type Position struct {
	Stream storage.ChangeStream `json:"stream"`
	From   int64                `json:"from,omitempty"`
	Change int64                `json:"change"`
}

// Record is an event as it crosses.
type Record struct {
	UID             string           `json:"uid"`
	Source          event.Source     `json:"source"`
	Change          int64            `json:"change"`
	OccurredAt      time.Time        `json:"occurred_at"`
	Content         string           `json:"content"`
	Metadata        event.Metadata   `json:"metadata"`
	File            *FileOrigin      `json:"file,omitempty"`
	Representations []Representation `json:"representations,omitempty"`
	Chunks          []Chunk          `json:"chunks,omitempty"`
}

// FileOrigin is a file as its computer knows it.
type FileOrigin struct {
	Computer     string        `json:"computer"`
	ComputerName string        `json:"computer_name"`
	UID          string        `json:"uid"`
	Version      int64         `json:"version"`
	Edits        []FileVersion `json:"edits,omitempty"`
}

// FileVersion is when a version of the file was saved, and its size.
type FileVersion struct {
	ModifiedAt time.Time `json:"modified_at"`
	Size       int64     `json:"size"`
}

// Representation is what a model derived from an image, audio or video.
type Representation struct {
	EntityType entity.Type             `json:"entity_type"`
	EntityKey  string                  `json:"entity_key"`
	Modality   representation.Modality `json:"modality"`
	Kind       representation.Kind     `json:"kind"`
	Model      string                  `json:"model"`
	Revision   int                     `json:"revision"`
	Content    string                  `json:"content"`
}

// Chunk is a piece of the content, by byte offsets, and its vector.
type Chunk struct {
	Ordinal int    `json:"n"`
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Vector  []byte `json:"vector"`
}

// Forgotten is an event the user erased.
type Forgotten struct {
	Source   event.Source `json:"source"`
	Computer string       `json:"computer,omitempty"`
	UID      string       `json:"uid"`
}
