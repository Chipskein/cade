package event

import (
	"maps"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Each source's metadata has a typed view. The stored form stays the flat
// string map (a JSON object in the database) with the same keys, so the
// types add compile-time names and parsing in one place without migrating
// stored events.

// Commit is a git event's metadata.
type Commit struct {
	Repository string
	Hash       string
	Author     string
	Email      string
	Files      []string
	Authorship Authorship
	// AuthorAlias is a name read from the author's e-mail ("fernanda
	// rocha" for "F. Rocha"), set only when the user turned that on (#24).
	AuthorAlias string
}

// Authorship says whether a commit is the user's. Commits are kept either
// way ("o que o Rui commitou?"), but "o que eu fiz?" must not count a
// colleague's work.
type Authorship string

const (
	// AuthorshipUnknown: stored before identities were known; treated as
	// the user's, so nothing disappears until the next git ingestion marks
	// it.
	AuthorshipUnknown Authorship = ""
	AuthorshipMine    Authorship = "mine"
	AuthorshipOther   Authorship = "other"
)

// IsOthersCommit reports a commit known to be someone else's.
func (e Event) IsOthersCommit() bool {
	return e.Source == SourceGit && e.Commit().Authorship == AuthorshipOther
}

// Visit is a browser event's metadata.
type Visit struct {
	Browser string
	URL     string
	Title   string
	// History is the history file the visit was read from.
	History string
}

// File is a file event's metadata. One event per path holds the current
// version: ModifiedAt is its revision, so a newer version replaces it.
// RemovedAt is set when the file disappeared from its directory.
type File struct {
	Path       string
	Size       int64
	ModifiedAt time.Time
	RemovedAt  time.Time
}

// IsUnder reports whether the file is folder itself or inside it; a
// sibling sharing the prefix ("Documents2") is not.
//
//	event.File{Path: "/home/ana/Documents/a.png"}.IsUnder("/home/ana/Documents") // true
func (f File) IsUnder(folder string) bool {
	prefix := FolderPrefix(folder)
	return f.Path == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(f.Path, prefix)
}

// FilePathUnder is the stored path of the file at relative (a "/" path,
// like a walk name or a file in a commit) under root. It uses "/" on
// every system, so folder filters, UIDs, entities and `ask --json` read
// the same on Windows as on Linux (#54).
//
//	event.FilePathUnder(`C:\Users\me\notes`, "a/b.md") // "C:/Users/me/notes/a/b.md" on Windows
func FilePathUnder(root, relative string) string {
	return pathpkg.Join(filepath.ToSlash(root), relative)
}

// FolderPrefix is the prefix of the stored paths inside folder: written
// with "/", the separator file events keep on every system (#54), and
// ending in one, so "Documents2" is not inside "Documents".
//
//	event.FolderPrefix(`C:\Users\ana\Documents`) // "C:/Users/ana/Documents/" on Windows
func FolderPrefix(folder string) string {
	return strings.TrimSuffix(filepath.ToSlash(folder), "/") + "/"
}

// ConversationKind says who a Teams message was addressed to.
type ConversationKind string

const (
	KindChat    ConversationKind = "chat"
	KindChannel ConversationKind = "canal"
	KindMeeting ConversationKind = "reunião"
	KindOther   ConversationKind = "conversa"
)

// Message is a Teams event's metadata.
type Message struct {
	ConversationID string
	Conversation   string
	Kind           ConversationKind
	MessageID      string
	Sender         string
	SenderMRI      string
	SentByMe       bool
	// Origin is the IndexedDB the message was read from.
	Origin   string
	Revision string
	// Text is the message as written, without the lines Content adds;
	// empty for events ingested before it was kept (schema version 1).
	Text string
}

// Metadata keys, as stored. PathKey is exported for the store to restore a
// path (schema version 20).
const (
	keyRepository     = "repository"
	keyHash           = "hash"
	keyAuthor         = "author"
	keyEmail          = "email"
	keyFiles          = "files"
	keyAuthorship     = "authorship"
	keyAuthorAlias    = "author_alias"
	keyBrowser        = "browser"
	keyURL            = "url"
	keyTitle          = "title"
	keyHistory        = "history"
	PathKey           = "path"
	keySize           = "size"
	keyRemovedAt      = "removed_at"
	keyConversationID = "conversation_id"
	keyConversation   = "conversation"
	keyKind           = "conversation_kind"
	keyMessageID      = "message_id"
	keySender         = "sender"
	keySenderMRI      = "sender_mri"
	keySentByMe       = "sent_by_me"
	keyOrigin         = "origin"
	keyText           = "text"
)

// Metadata is the stored form of c; the alias key is left out when there
// is none, so turning aliases off leaves no trace in the metadata.
func (c Commit) Metadata() Metadata {
	metadata := Metadata{keyRepository: c.Repository, keyHash: c.Hash, keyAuthor: c.Author, keyEmail: c.Email, keyFiles: strings.Join(c.Files, "\n"),
		keyAuthorship: string(c.Authorship)}
	if c.AuthorAlias != "" {
		metadata[keyAuthorAlias] = c.AuthorAlias
	}
	return metadata
}

// Commit reads e's metadata as a commit; fields absent from it are empty.
func (e Event) Commit() Commit {
	m := e.Metadata
	return Commit{Repository: m[keyRepository], Hash: m[keyHash], Author: m[keyAuthor], Email: m[keyEmail], Files: splitLines(m[keyFiles]),
		Authorship: Authorship(m[keyAuthorship]), AuthorAlias: m[keyAuthorAlias]}
}

// WithAuthorAlias is e with alias as its commit's author alias, or with
// none when alias is "", the rest of the metadata untouched.
func (e Event) WithAuthorAlias(alias string) Event {
	metadata := maps.Clone(e.Metadata)
	delete(metadata, keyAuthorAlias)
	if alias != "" {
		metadata[keyAuthorAlias] = alias
	}
	e.Metadata = metadata
	return e
}

// Metadata is the stored form of v.
func (v Visit) Metadata() Metadata {
	return Metadata{keyBrowser: v.Browser, keyURL: v.URL, keyTitle: v.Title, keyHistory: v.History}
}

// Visit reads e's metadata as a page visit.
func (e Event) Visit() Visit {
	m := e.Metadata
	return Visit{Browser: m[keyBrowser], URL: m[keyURL], Title: m[keyTitle], History: m[keyHistory]}
}

// Metadata is the stored form of f.
func (f File) Metadata() Metadata {
	return Metadata{PathKey: f.Path, keySize: strconv.FormatInt(f.Size, 10),
		RevisionKey: nanosText(f.ModifiedAt), keyRemovedAt: nanosText(f.RemovedAt)}
}

// File reads e's metadata as a file.
func (e Event) File() File {
	size, _ := strconv.ParseInt(e.Metadata[keySize], 10, 64)
	return File{Path: e.Metadata[PathKey], Size: size, ModifiedAt: nanosTime(e.Metadata[RevisionKey]), RemovedAt: nanosTime(e.Metadata[keyRemovedAt])}
}

// RemovedAtKey is the metadata entry the store sets when a file vanished.
const RemovedAtKey = keyRemovedAt

// ConversationIDKey and SentByMeKey are a message's conversation and
// whether the user sent it, for the store's queries on them (#86).
const (
	ConversationIDKey = keyConversationID
	SentByMeKey       = keySentByMe
)

// Times are stored as Unix nanoseconds, which also order as revisions;
// the zero time is stored as "".
func nanosText(moment time.Time) string {
	if moment.IsZero() {
		return ""
	}
	return strconv.FormatInt(moment.UnixNano(), 10)
}

func nanosTime(text string) time.Time {
	nanos, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(0, nanos)
}

// Metadata is the stored form of m.
func (m Message) Metadata() Metadata {
	return Metadata{keyConversationID: m.ConversationID, keyConversation: m.Conversation, keyKind: string(m.Kind),
		keyMessageID: m.MessageID, keySender: m.Sender, keySenderMRI: m.SenderMRI, keySentByMe: strconv.FormatBool(m.SentByMe),
		keyOrigin: m.Origin, RevisionKey: m.Revision, keyText: m.Text}
}

// Message reads e's metadata as a Teams message.
func (e Event) Message() Message {
	m := e.Metadata
	return Message{ConversationID: m[keyConversationID], Conversation: m[keyConversation], Kind: ConversationKind(m[keyKind]),
		MessageID: m[keyMessageID], Sender: m[keySender], SenderMRI: m[keySenderMRI], SentByMe: m[keySentByMe] == "true",
		Origin: m[keyOrigin], Revision: m[RevisionKey], Text: m[keyText]}
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}
