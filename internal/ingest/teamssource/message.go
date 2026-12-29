package teamssource

import (
	"strings"
	"time"

	"github.com/chipskein/cade/internal/event"
	"github.com/chipskein/cade/internal/htmltext"
	"github.com/chipskein/cade/internal/ingest"
	"github.com/chipskein/cade/internal/v8value"
)

// Only user-authored messages are ingested. Other types carry XML metadata
// (calls, recordings, transcripts) or membership changes, not conversation.
var conversationMessageTypes = map[string]bool{"RichText/Html": true, "Text": true}

// System streams re-post messages from other conversations (the activity
// feed) or log calls; ingesting them duplicated announcements under an
// unknown sender.
var skippedThreadTypes = map[string]bool{"streamofnotifications": true, "streamofcalllogs": true}

// messageContext is what a message needs from the rest of the database.
type messageContext struct {
	conversations map[string]conversationInfo
	senders       map[string]string
	origin        string
	captions      ingest.ImageCaptions
	// emitted keeps a message cached in both reply-chain stores from being
	// emitted twice.
	emitted map[string]bool
}

// teamsMessage holds the fields read from one messageMap entry.
type teamsMessage struct {
	id             string
	conversationID string
	sender         string
	senderMRI      string
	text           string
	sentAt         time.Time
	sentByMe       bool
	// images are the AMS images the message shows (images.go).
	images []string
	// version changes on every edit (a millisecond stamp); it becomes the
	// event revision, so a re-ingest replaces the text with the newest.
	version string
}

// parseMessage extracts a conversation message, reporting false for
// system messages, deleted messages and messages with neither text nor an
// image.
func parseMessage(value *v8value.Value, senders map[string]string) (teamsMessage, bool) {
	if !isConversationMessage(value) {
		return teamsMessage{}, false
	}
	html := value.Get("content").String()
	message := teamsMessage{
		id:             value.Get("id").String(),
		conversationID: value.Get("conversationId").String(),
		sender:         senderName(value, senders),
		senderMRI:      value.Get("creator").String(),
		text:           htmltext.ToText(html),
		images:         imageURLs(html),
		sentAt:         arrivalTime(value),
		sentByMe:       value.Get("isSentByCurrentUser").IsTrue(),
		version:        value.Get("version").String(),
	}
	hasContent := message.text != "" || len(message.images) > 0
	valid := message.id != "" && message.conversationID != "" && hasContent && !message.sentAt.IsZero()
	return message, valid
}

func isConversationMessage(value *v8value.Value) bool {
	return conversationMessageTypes[value.Get("messageType").String()] &&
		!skippedThreadTypes[value.Get("threadType").String()] && !isDeleted(value)
}

// isDeleted reports a deletionInfo object; live messages have it undefined.
func isDeleted(value *v8value.Value) bool {
	info := value.Get("deletionInfo")
	return info != nil && info.Kind == v8value.KindObject
}

// senderName falls back to the profile cache by MRI when the message
// itself carries no display name.
func senderName(value *v8value.Value, senders map[string]string) string {
	for _, field := range []string{"imDisplayName", "fromDisplayNameInToken"} {
		if name := strings.TrimSpace(value.Get(field).String()); name != "" {
			return name
		}
	}
	return firstNonEmpty(senders[value.Get("creator").String()], "desconhecido")
}

// arrivalTime prefers the server timestamp; the client one is a fallback
// for messages still pending delivery.
func arrivalTime(value *v8value.Value) time.Time {
	for _, field := range []string{"originalArrivalTime", "clientArrivalTime"} {
		millis := value.Get(field)
		if millis != nil && millis.Kind == v8value.KindNumber && millis.Number > 0 {
			return time.UnixMilli(int64(millis.Number))
		}
	}
	return time.Time{}
}

// toEvent keys deduplication on conversation + message id: the same
// message cached by both Teams origins, or ingested twice, stays one event.
// Edits keep their id; the version is the revision that lets a re-ingest
// replace the stored text with the edited one.
func (m teamsMessage) toEvent(conversation conversationInfo, origin string) event.Event {
	message := event.Message{ConversationID: m.conversationID, Conversation: conversation.title, Kind: conversation.kind,
		MessageID: m.id, Sender: m.sender, SenderMRI: m.senderMRI, SentByMe: m.sentByMe, Origin: origin, Revision: m.version, Text: m.text}
	metadata := message.Metadata()
	if len(m.images) > 0 {
		metadata[event.ImageURLsKey] = strings.Join(m.images, "\n")
	}
	return event.Event{
		UID:       event.StableID(event.SourceTeams, m.conversationID, m.id),
		Timestamp: m.sentAt,
		Source:    event.SourceTeams,
		Content:   message.Content(),
		Metadata:  metadata,
	}
}
