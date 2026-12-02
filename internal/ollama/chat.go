package ollama

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"davish/internal/apperr"
	"davish/internal/events"
)

// ChatMessage is one turn of a conversation.
type ChatMessage struct {
	// Role is "system", "user" or "assistant".
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatEvent is a piece of a reply, sent as ollama:chat.
type ChatEvent struct {
	StreamID string `json:"streamID"`
	// Delta is the reply text since the last event.
	Delta string `json:"delta"`
	// Thinking is the model's reasoning since the last event, for models
	// that send it apart from the reply.
	Thinking string `json:"thinking,omitempty"`
	Done     bool   `json:"done"`
	Canceled bool   `json:"canceled,omitempty"`
	// EvalCount and EvalDurationNs, on the last event, give tokens per second.
	EvalCount      int64         `json:"evalCount,omitempty"`
	EvalDurationNs int64         `json:"evalDurationNs,omitempty"`
	Error          *apperr.Error `json:"error,omitempty"`
}

// chatBody is the request /api/chat takes.
type chatBody struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

// chatLine is one line of Ollama's chat stream.
type chatLine struct {
	Message struct {
		Content  string `json:"content"`
		Thinking string `json:"thinking"`
	} `json:"message"`
	Done         bool   `json:"done"`
	EvalCount    int64  `json:"eval_count"`
	EvalDuration int64  `json:"eval_duration"`
	Error        string `json:"error"`
}

// Chat sends a conversation to model and returns at once with the ID of
// the reply's stream; ollama:chat events carry the reply. Nothing is kept,
// and nothing goes to the Command log: a chat changes nothing on the server.
func (s *Service) Chat(serverID, host string, port int, model string, messages []ChatMessage) (string, error) {
	if err := checkAddr(host, port); err != nil {
		return "", err
	}
	if err := CheckModel(model); err != nil {
		return "", err
	}
	if len(messages) == 0 {
		return "", apperr.New(apperr.InvalidInput, "nothing to send")
	}
	for _, m := range messages {
		switch m.Role {
		case "system", "user", "assistant":
		default:
			return "", apperr.New(apperr.InvalidInput, "unknown chat role")
		}
	}
	id, err := streamID()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.chats[id] = cancel
	s.mu.Unlock()
	go s.runChat(ctx, id, serverID, host, port, chatBody{Model: model, Messages: messages, Stream: true})
	return id, nil
}

// StopChat ends a reply where it is.
func (s *Service) StopChat(streamID string) {
	s.mu.Lock()
	cancel := s.chats[streamID]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func streamID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", apperr.Wrap(apperr.Internal, "random stream id", err)
	}
	return hex.EncodeToString(b[:]), nil
}

func (s *Service) runChat(ctx context.Context, id, serverID, host string, port int, body chatBody) {
	defer func() {
		s.mu.Lock()
		cancel := s.chats[id]
		delete(s.chats, id)
		s.mu.Unlock()
		if cancel != nil {
			cancel()
		}
	}()
	last := ChatEvent{StreamID: id, Done: true}
	err := s.streamChat(ctx, id, serverID, host, port, body, &last)
	switch {
	case err == nil:
	case ctx.Err() != nil:
		last.Canceled = true
	default:
		var ae *apperr.Error
		if !errors.As(err, &ae) {
			ae = apperr.Wrap(apperr.Internal, "chat failed", err)
		}
		last.Error = ae
	}
	s.emit.Emit(events.OllamaChat, last)
}

// streamChat reads the reply, sending what came every ChatEvery; what is
// left goes into last, the final event.
func (s *Service) streamChat(ctx context.Context, id, serverID, host string, port int, body chatBody, last *ChatEvent) error {
	resp, err := s.do(ctx, serverID, host, port, http.MethodPost, "/api/chat", body)
	if err != nil {
		return err
	}
	defer resp.Body.Close() //nolint:errcheck // read to the end or cancelled
	if resp.StatusCode/100 != 2 {
		return apiError(resp, hostPort(host, port))
	}

	lines := make(chan chatLine, 64)
	var readErr error
	go func(r io.Reader) {
		defer close(lines)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for sc.Scan() {
			var l chatLine
			if json.Unmarshal(sc.Bytes(), &l) != nil {
				continue
			}
			lines <- l
			if l.Done || l.Error != "" {
				return
			}
		}
		readErr = sc.Err()
	}(resp.Body)

	tick := time.NewTicker(s.opt.ChatEvery)
	defer tick.Stop()
	var delta, thinking strings.Builder
	flush := func() {
		if delta.Len() == 0 && thinking.Len() == 0 {
			return
		}
		s.emit.Emit(events.OllamaChat, ChatEvent{StreamID: id, Delta: delta.String(), Thinking: thinking.String()})
		delta.Reset()
		thinking.Reset()
	}
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				last.Delta, last.Thinking = delta.String(), thinking.String()
				if readErr != nil {
					return apperr.Wrap(apperr.OllamaUnreachable, "the connection to Ollama ended during the reply", readErr)
				}
				return apperr.New(apperr.OllamaUnreachable, "the connection to Ollama ended during the reply")
			}
			if l.Error != "" {
				last.Delta, last.Thinking = delta.String(), thinking.String()
				return apperr.New(apperr.OllamaFailed, l.Error)
			}
			delta.WriteString(l.Message.Content)
			thinking.WriteString(l.Message.Thinking)
			if l.Done {
				last.Delta, last.Thinking = delta.String(), thinking.String()
				last.EvalCount, last.EvalDurationNs = l.EvalCount, l.EvalDuration
				return nil
			}
		case <-tick.C:
			flush()
		}
	}
}
