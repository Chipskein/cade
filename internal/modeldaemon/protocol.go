// Package modeldaemon keeps both models loaded in one process and lends them
// to `cade ask` over a local socket (#109). It serves models, not questions:
// the ask still opens the database, searches and prints, so the daemon never
// sees the database or its key.
package modeldaemon

import (
	"encoding/json"

	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/localsocket"
)

// messageKind says what a message asks for or answers. Each message is one
// line of JSON.
type messageKind string

// What a client asks for.
const (
	kindAsk        messageKind = "ask"
	kindEmbed      messageKind = "embed"
	kindGenerate   messageKind = "generate"
	kindStructured messageKind = "structured"
	kindStatus     messageKind = "status"
	kindStop       messageKind = "stop"
)

// What the daemon answers. Generating answers any number of prompt and piece
// messages before the reply.
const (
	kindReady       messageKind = "ready"
	kindOtherModels messageKind = "other_models"
	kindVector      messageKind = "vector"
	kindPrompt      messageKind = "prompt"
	kindPiece       messageKind = "piece"
	kindReply       messageKind = "reply"
	kindFailure     messageKind = "failure"
	kindStopping    messageKind = "stopping"
)

// exactText crosses as base64: a JSON string would replace invalid UTF-8,
// and the answer could differ from the one given without the daemon.
type exactText []byte

type chatLine struct {
	Role    llm.ChatRole `json:"role"`
	Content exactText    `json:"content"`
}

// request is one message from a client; Kind says which fields it uses.
type request struct {
	Kind      messageKind `json:"kind"`
	Identity  Identity    `json:"identity,omitzero"`
	Text      exactText   `json:"text,omitempty"`
	Messages  []chatLine  `json:"messages,omitempty"`
	MaxTokens int         `json:"max_tokens,omitempty"`
	Grammar   exactText   `json:"grammar,omitempty"`
}

// response is one message from the daemon; Kind says which fields it uses.
type response struct {
	Kind   messageKind `json:"kind"`
	Vector []float32   `json:"vector,omitempty"`
	Text   exactText   `json:"text,omitempty"`
	Done   int         `json:"done,omitempty"`
	Total  int         `json:"total,omitempty"`
	Status Status      `json:"status,omitzero"`
}

func toChatLines(messages []llm.ChatMessage) []chatLine {
	lines := make([]chatLine, len(messages))
	for i, message := range messages {
		lines[i] = chatLine{Role: message.Role, Content: exactText(message.Content)}
	}
	return lines
}

func toChatMessages(lines []chatLine) []llm.ChatMessage {
	messages := make([]llm.ChatMessage, len(lines))
	for i, line := range lines {
		messages[i] = llm.ChatMessage{Role: line.Role, Content: string(line.Content)}
	}
	return messages
}

// messageStream reads and writes the messages of one connection.
type messageStream struct {
	conn    localsocket.Conn
	encoder *json.Encoder
	decoder *json.Decoder
}

func newMessageStream(conn localsocket.Conn) messageStream {
	return messageStream{conn: conn, encoder: json.NewEncoder(conn), decoder: json.NewDecoder(conn)}
}
