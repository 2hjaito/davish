// Package mcp lets the user's own AI agent (Claude Code, Codex, Cursor…) look
// at their servers through Davish, read-only, over the Model Context
// Protocol (ADR 0048). The agent runs `Davish mcp`, a bridge that relays
// JSON-RPC between its stdio and the running app over a local socket; the
// app answers with the tools in tools.go. Nothing here talks to an AI
// provider, opens a network port or runs a command that is not read-only.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// ProtocolVersion is the newest MCP revision this server speaks. A client
// asking for an older one it also knows gets that one.
const ProtocolVersion = "2025-06-18"

var knownVersions = []string{ProtocolVersion, "2025-03-26", "2024-11-05"}

// MaxResult bounds what one tool call returns, in bytes.
const MaxResult = 64 << 10

// maxLine bounds one JSON-RPC message.
const maxLine = 1 << 20

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeNoMethod       = -32601
	codeInvalidParams  = -32602
)

// Tool is one thing the agent may call: a name, what it does, the JSON
// Schema of its arguments, and the call itself, whose text goes back to
// the agent. An error is shown to the agent as the tool's failure.
type Tool struct {
	Name        string
	Description string
	Schema      map[string]any
	Call        func(ctx context.Context, args json.RawMessage) (string, error)
}

// Server answers MCP requests with a fixed set of tools.
type Server struct {
	Name, Version string
	Tools         []Tool
	// Instructions is told to the agent once, at initialize.
	Instructions string
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve reads one JSON-RPC message per line from r and writes the answers
// to w, until r ends or ctx is done. Requests run one after another, as an
// agent sends them.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	var mu sync.Mutex
	write := func(resp *response) error {
		b, err := json.Marshal(resp)
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		_, err = w.Write(append(b, '\n'))
		return err
	}
	for sc.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if resp := s.handle(ctx, []byte(line)); resp != nil {
			if err := write(resp); err != nil {
				return err
			}
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// handle answers one message; nil for a notification, which gets none.
func (s *Server) handle(ctx context.Context, line []byte) *response {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return fail(json.RawMessage("null"), codeParse, "not JSON")
	}
	notification := len(req.ID) == 0
	if req.JSONRPC != "2.0" || req.Method == "" {
		if notification {
			return nil
		}
		return fail(req.ID, codeInvalidRequest, "not a JSON-RPC 2.0 request")
	}
	if notification {
		return nil // notifications/initialized, cancelled: nothing to answer
	}
	switch req.Method {
	case "initialize":
		return ok(req.ID, s.initialize(req.Params))
	case "ping":
		return ok(req.ID, map[string]any{})
	case "tools/list":
		return ok(req.ID, s.list())
	case "tools/call":
		return s.call(ctx, req)
	}
	return fail(req.ID, codeNoMethod, "no method "+req.Method)
}

func (s *Server) initialize(params json.RawMessage) map[string]any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(params, &p)
	version := ProtocolVersion
	if slices.Contains(knownVersions, p.ProtocolVersion) {
		version = p.ProtocolVersion
	}
	out := map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
	}
	if s.Instructions != "" {
		out["instructions"] = s.Instructions
	}
	return out
}

func (s *Server) list() map[string]any {
	tools := make([]map[string]any, 0, len(s.Tools))
	for _, t := range s.Tools {
		tools = append(tools, map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"inputSchema": t.Schema,
			"annotations": map[string]any{"readOnlyHint": true, "openWorldHint": false},
		})
	}
	return map[string]any{"tools": tools}
}

func (s *Server) call(ctx context.Context, req request) *response {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return fail(req.ID, codeInvalidParams, "bad tools/call parameters")
	}
	i := slices.IndexFunc(s.Tools, func(t Tool) bool { return t.Name == p.Name })
	if i < 0 {
		return fail(req.ID, codeInvalidParams, "no tool "+p.Name)
	}
	if len(p.Arguments) == 0 || string(p.Arguments) == "null" {
		p.Arguments = json.RawMessage("{}")
	}
	text, err := s.Tools[i].Call(ctx, p.Arguments)
	if err != nil {
		return ok(req.ID, result(err.Error(), true))
	}
	return ok(req.ID, result(Clip(text, MaxResult), false))
}

func result(text string, isError bool) map[string]any {
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}
}

func ok(id json.RawMessage, v any) *response {
	return &response{JSONRPC: "2.0", ID: id, Result: v}
}

func fail(id json.RawMessage, code int, msg string) *response {
	return &response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}

// Clip cuts text to at most n bytes on a rune boundary, saying so.
func Clip(text string, n int) string {
	if len(text) <= n {
		return text
	}
	const note = "\n[cut: the result was longer than Davish sends]"
	cut := n - len(note)
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut] + note
}
