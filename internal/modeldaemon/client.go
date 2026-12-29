package modeldaemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/localsocket"
)

var (
	// ErrOtherModels means the daemon runs another build, other models or
	// other settings than this ask.
	ErrOtherModels = errors.New("the cade daemon runs another build or other models")
	// ErrDaemonEnded means the daemon went away while serving.
	ErrDaemonEnded = errors.New("the cade daemon ended before answering; ask again")
)

// controlLimit bounds status and stop, which a running daemon answers at
// once: one frozen by a signal must not freeze them.
const controlLimit = 3 * time.Second

// Session is one ask's use of the daemon's models. It is an llm.Embedder, an
// llm.Generator and an llm.StructuredGenerator.
type Session struct {
	stream   messageStream
	ctx      context.Context
	closeNow func()
}

// Connect waits for the daemon's models. It fails with
// localsocket.ErrNoListener when no daemon runs, and with ErrOtherModels when
// it would answer differently from models loaded here. When ctx ends, the
// session does.
//
//	session, err := modeldaemon.Connect(ctx, endpoint, identity)
func Connect(ctx context.Context, endpoint localsocket.Endpoint, identity Identity) (*Session, error) {
	session, err := openSession(ctx, endpoint)
	if err != nil {
		return nil, err
	}
	if _, err := session.exchange(request{Kind: kindAsk, Identity: identity}, kindReady, llm.GenerationProgress{}); err != nil {
		session.closeNow()
		return nil, err
	}
	return session, nil
}

func openSession(ctx context.Context, endpoint localsocket.Endpoint) (*Session, error) {
	conn, err := endpoint.Dial()
	if err != nil {
		return nil, err
	}
	return &Session{stream: newMessageStream(conn), ctx: ctx, closeNow: closeOnEnd(ctx, conn)}, nil
}

// Close gives the models back.
func (s *Session) Close() error {
	s.closeNow()
	return nil
}

// Embed implements llm.Embedder.
func (s *Session) Embed(text string) ([]float32, error) {
	answer, err := s.exchange(request{Kind: kindEmbed, Text: exactText(text)}, kindVector, llm.GenerationProgress{})
	return answer.Vector, err
}

// Generate implements llm.Generator.
func (s *Session) Generate(ctx context.Context, messages []llm.ChatMessage, maxTokens int, progress llm.GenerationProgress) (string, error) {
	return s.generate(ctx, request{Kind: kindGenerate, Messages: toChatLines(messages), MaxTokens: maxTokens}, progress)
}

// GenerateStructured implements llm.StructuredGenerator.
func (s *Session) GenerateStructured(ctx context.Context, messages []llm.ChatMessage, maxTokens int, grammar string) (string, error) {
	wanted := request{Kind: kindStructured, Messages: toChatLines(messages), MaxTokens: maxTokens, Grammar: exactText(grammar)}
	return s.generate(ctx, wanted, llm.GenerationProgress{})
}

// generate closes the session when ctx ends, which stops the daemon's work:
// the protocol has no other way to interrupt it.
func (s *Session) generate(ctx context.Context, wanted request, progress llm.GenerationProgress) (string, error) {
	stop := context.AfterFunc(ctx, s.closeNow)
	defer stop()
	answer, err := s.exchange(wanted, kindReply, progress)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return string(answer.Text), err
}

// exchange sends wanted and reads until the answer of kind final.
func (s *Session) exchange(wanted request, final messageKind, progress llm.GenerationProgress) (response, error) {
	if err := s.stream.encoder.Encode(wanted); err != nil {
		return response{}, s.lost(err)
	}
	for {
		var answer response
		if err := s.stream.decoder.Decode(&answer); err != nil {
			return response{}, s.lost(err)
		}
		switch answer.Kind {
		case final:
			return answer, nil
		case kindPrompt:
			progress.NotifyPrompt(answer.Done, answer.Total)
		case kindPiece:
			progress.NotifyToken(string(answer.Text))
		default:
			return response{}, unexpectedAnswer(answer, final)
		}
	}
}

func unexpectedAnswer(answer response, final messageKind) error {
	switch answer.Kind {
	case kindOtherModels:
		return ErrOtherModels
	case kindFailure:
		return fmt.Errorf("cade daemon: %s", answer.Text)
	}
	return fmt.Errorf("the cade daemon answered %q, expected %q", answer.Kind, final)
}

// lost says why the connection broke: the user interrupted, or the daemon
// ended.
func (s *Session) lost(err error) error {
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	return fmt.Errorf("%w (%v)", ErrDaemonEnded, err)
}

// ReadStatus asks the daemon for its status, or fails with
// localsocket.ErrNoListener.
func ReadStatus(ctx context.Context, endpoint localsocket.Endpoint) (Status, error) {
	answer, err := control(ctx, endpoint, kindStatus, kindStatus)
	return answer.Status, err
}

// RequestStop asks the daemon to end, interrupting an ask it is serving.
func RequestStop(ctx context.Context, endpoint localsocket.Endpoint) error {
	_, err := control(ctx, endpoint, kindStop, kindStopping)
	return err
}

func control(ctx context.Context, endpoint localsocket.Endpoint, wanted, final messageKind) (response, error) {
	ctx, cancel := context.WithTimeout(ctx, controlLimit)
	defer cancel()
	session, err := openSession(ctx, endpoint)
	if err != nil {
		return response{}, err
	}
	defer session.closeNow()
	return session.exchange(request{Kind: wanted}, final, llm.GenerationProgress{})
}
