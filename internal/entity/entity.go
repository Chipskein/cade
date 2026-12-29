// Package entity names the things that exist across events (a person, a
// file) as opposed to the events where they appear. The store derives an
// event's entities from the event itself (RefsOf), so ingestion and the
// schema migration link the same entities and collectors stay unaware.
package entity

// Type is what an entity is, stored as entities.type. The types share one
// table; what differs between them lives in the entity's metadata.
type Type string

const (
	TypePerson     Type = "person"
	TypeFile       Type = "file"
	TypeImage      Type = "image"
	TypeAudio      Type = "audio"
	TypeVideo      Type = "video"
	TypeRepository Type = "repository"
	TypeProject    Type = "project"
	TypeMessage    Type = "message"
	TypeURL        Type = "url"
	TypeObject     Type = "object"
)

// Role is how an event refers to an entity, stored as event_entities.role.
type Role string

const (
	RoleSender    Role = "sender"
	RoleAuthor    Role = "author"
	RoleMentioned Role = "mentioned"
	// RoleSubject is the entity the event is about: a file's own event.
	RoleSubject Role = "subject"
	// RoleChanged is a file a commit changed.
	RoleChanged Role = "changed"
	// RoleShows is the image a file event's file holds: copies of one
	// image are files of their own and one Image, with one description.
	RoleShows Role = "shows"
	// RolePageImage is a scanned page of a PDF (#108). It is not RoleShows: a
	// question about images must not return a contract, and a message's
	// attachment with the PDF's name must not link to its pages.
	RolePageImage Role = "page-image"
	// RolePlays is the audio, or a video's sound, a file event's file holds: copies of one audio
	// are files of their own and one Audio, with one transcript (#59).
	RolePlays Role = "plays"
	// RoleRecords is the video a file event's file holds, so a copy of it is
	// found by its hash (#60).
	RoleRecords Role = "records"
	// RoleVideoFrame is a picture of a video (#60). Like a page, it is not
	// RoleShows: a question about images must not return a video.
	RoleVideoFrame Role = "video-frame"
	// RoleAppears is a person whose face the user confirmed in the image the
	// event shows (#23). It comes from the faces, never from RefsOf.
	RoleAppears Role = "appears"
)

// Relation is how one entity relates to another, stored as
// relationships.relation; each relation comes from one event.
type Relation string

const (
	// RelationChanged: a commit's author changed one of its files.
	RelationChanged Relation = "changed"
	// RelationAppearsIn: the user confirmed a person's face in an image.
	RelationAppearsIn Relation = "appears_in"
)

// Ref is one entity an event refers to. Key identifies the entity within
// its type (a person's listing.NameKey, a file's path); Name is how this
// event writes it, kept as the entity's name when it is first seen.
type Ref struct {
	Type Type
	Key  string
	Name string
	Role Role
}

// RelationRef is one relation an event states between two of its refs.
type RelationRef struct {
	From     Ref
	Relation Relation
	To       Ref
}
