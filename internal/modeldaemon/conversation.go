package modeldaemon

import (
	"context"
	"fmt"

	"github.com/chipskein/cade/internal/llm"
	"github.com/chipskein/cade/internal/localsocket"
)

// conversation serves one connection.
type conversation struct {
	server *Server
	stream messageStream
	// cancel ends the conversation, and what it is generating.
	cancel context.CancelFunc
	// asking is true once this connection has the models.
	asking bool
}

func (s *Server) converse(ctx context.Context, conn localsocket.Conn) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer closeOnEnd(ctx, conn)()
	c := &conversation{server: s, stream: newMessageStream(conn), cancel: cancel}
	defer c.returnModels()
	requests := make(chan request)
	go c.readRequests(ctx, requests)
	for {
		select {
		case <-ctx.Done():
			return
		case next := <-requests:
			c.answer(ctx, next)
		}
	}
}

// readRequests keeps reading while a request is served, so an ask stopped
// with Ctrl-C, whose connection closes, stops its generation too.
func (c *conversation) readRequests(ctx context.Context, requests chan<- request) {
	defer c.cancel()
	for {
		var next request
		if err := c.stream.decoder.Decode(&next); err != nil {
			return
		}
		select {
		case requests <- next:
		case <-ctx.Done():
			return
		}
	}
}

func (c *conversation) answer(ctx context.Context, next request) {
	switch next.Kind {
	case kindStatus:
		c.send(response{Kind: kindStatus, Status: c.server.currentStatus()})
	case kindStop:
		c.send(response{Kind: kindStopping})
		c.server.stop()
	case kindAsk:
		c.takeModels(ctx, next.Identity)
	default:
		c.runModel(ctx, next)
	}
}

func (s *Server) currentStatus() Status {
	status := s.status
	status.Asks = s.asks.Load()
	return status
}

// takeModels waits for the ask before this one, which left the prompt memory
// as empty as a process of its own would find it.
func (c *conversation) takeModels(ctx context.Context, wanted Identity) {
	switch {
	case wanted != c.server.identity:
		c.send(response{Kind: kindOtherModels})
	case c.asking:
		c.fail("this connection already has the models, expected one ask per connection")
	case c.waitTurn(ctx):
		c.server.asks.Add(1)
		c.send(response{Kind: kindReady})
	}
}

// waitTurn is false when the client left before its turn came.
func (c *conversation) waitTurn(ctx context.Context) bool {
	c.server.idle.begin()
	select {
	case c.server.turn <- struct{}{}:
		c.asking = true
	case <-ctx.Done():
		c.server.idle.end()
	}
	return c.asking
}

// returnModels empties the prompt memory now, not when the next ask comes:
// the question and its evidence must not wait there meanwhile.
func (c *conversation) returnModels() {
	if !c.asking {
		return
	}
	c.server.models.Generator.ForgetPrompt()
	<-c.server.turn
	c.server.idle.end()
}

func (c *conversation) runModel(ctx context.Context, next request) {
	if !c.asking {
		c.fail(fmt.Sprintf("request %q before %q, expected the other order", next.Kind, kindAsk))
		return
	}
	models, messages := c.server.models, toChatMessages(next.Messages)
	switch next.Kind {
	case kindEmbed:
		vector, err := models.Embedder.Embed(string(next.Text))
		c.finish(response{Kind: kindVector, Vector: vector}, err)
	case kindGenerate:
		c.finishReply(models.Generator.Generate(ctx, messages, next.MaxTokens, c.progress()))
	case kindStructured:
		c.finishReply(models.Generator.GenerateStructured(ctx, messages, next.MaxTokens, string(next.Grammar)))
	default:
		c.fail(fmt.Sprintf("unknown request %q", next.Kind))
	}
}

func (c *conversation) finishReply(reply string, err error) {
	c.finish(response{Kind: kindReply, Text: exactText(reply)}, err)
}

func (c *conversation) progress() llm.GenerationProgress {
	return llm.GenerationProgress{
		PromptProcessed: func(done, total int) { c.send(response{Kind: kindPrompt, Done: done, Total: total}) },
		TokenGenerated:  func(piece string) { c.send(response{Kind: kindPiece, Text: exactText(piece)}) },
	}
}

func (c *conversation) finish(result response, err error) {
	if err != nil {
		c.fail(err.Error())
		return
	}
	c.send(result)
}

func (c *conversation) fail(reason string) {
	c.send(response{Kind: kindFailure, Text: exactText(reason)})
}

// send ends the conversation when the client is gone.
func (c *conversation) send(message response) {
	if err := c.stream.encoder.Encode(message); err != nil {
		c.cancel()
	}
}
