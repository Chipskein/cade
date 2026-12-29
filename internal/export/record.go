// Package export writes what cade keeps as JSON Lines, one event per line
// with what was derived from it, so the user can take a complete,
// machine-readable copy (#85; PRIVACY, access and portability). Vectors
// are left out: they mean nothing outside the model that made them.
package export

import (
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/listing"
	"github.com/chipskein/cade/internal/storage"
)

// Record is one line of the export.
type Record struct {
	UID             string           `json:"uid"`
	Source          event.Source     `json:"source"`
	OccurredAt      time.Time        `json:"occurred_at"`
	Content         string           `json:"content"`
	Metadata        event.Metadata   `json:"metadata"`
	People          []Person         `json:"people,omitempty"`
	Entities        []Entity         `json:"entities,omitempty"`
	Relations       []Relation       `json:"relations,omitempty"`
	Representations []Representation `json:"representations,omitempty"`
	Faces           []Face           `json:"faces,omitempty"`
}

// Person is a name the people index keeps for the event.
type Person struct {
	Role listing.Role `json:"role"`
	Name string       `json:"name"`
}

// EntityKey names an entity across the export.
type EntityKey struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

// Entity is what the event refers to, and how.
type Entity struct {
	EntityKey
	Name string `json:"name"`
	Role string `json:"role"`
}

// Relation is what the event states between two entities.
type Relation struct {
	From       EntityKey `json:"from"`
	Relation   string    `json:"relation"`
	To         EntityKey `json:"to"`
	Confidence *float64  `json:"confidence,omitempty"`
}

// Representation is what a model derived from one of the event's
// entities, such as an image's description.
type Representation struct {
	Entity   EntityKey `json:"entity"`
	Modality string    `json:"modality"`
	Kind     string    `json:"kind"`
	Model    string    `json:"model"`
	Revision int       `json:"revision"`
	Content  string    `json:"content"`
}

// Face is a face found in the image the event shows (#23), numbered from the
// left. Its vector is left out, as every vector; Person is who the user said
// it is.
type Face struct {
	Image      EntityKey `json:"image"`
	Number     int       `json:"number"`
	Box        Box       `json:"box"`
	Confidence float64   `json:"confidence"`
	Person     string    `json:"person,omitempty"`
}

// Box is a place in an image, in fractions of its sides.
type Box struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func keyOf(stored storage.Entity) EntityKey {
	return EntityKey{Type: string(stored.Type), Key: stored.Key}
}

func peopleOf(ev event.Event) []Person {
	var people []Person
	for _, entry := range listing.PeopleOf(ev) {
		people = append(people, Person{Role: entry.Role, Name: entry.Name})
	}
	return people
}

func relationsOf(stored []storage.Relationship) []Relation {
	var relations []Relation
	for _, relation := range stored {
		relations = append(relations, Relation{From: keyOf(relation.From), Relation: string(relation.Relation), To: keyOf(relation.To), Confidence: relation.Confidence})
	}
	return relations
}

func representationsOf(owner storage.Entity, stored []storage.StoredRepresentation) []Representation {
	var representations []Representation
	for _, rep := range stored {
		representations = append(representations, Representation{Entity: keyOf(owner), Modality: string(rep.Modality), Kind: string(rep.Kind),
			Model: rep.Model, Revision: rep.Revision, Content: rep.Content})
	}
	return representations
}

func facesOf(image storage.Entity, stored []storage.StoredFace) []Face {
	var faces []Face
	for _, found := range stored {
		faces = append(faces, Face{Image: keyOf(image), Number: found.Number, Box: Box(found.Box), Confidence: found.Confidence, Person: found.Person})
	}
	return faces
}
