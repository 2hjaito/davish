package assistant

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// ToolPrefix starts the name of every tool Davish's MCP server gives the
// agent; the init line must list no other tool.
const ToolPrefix = "mcp__davish__"

// The kinds of Event, in the order a turn usually brings them.
const (
	KindReady      = "ready"      // the agent started, with only Davish's tools; Claude Code says so once the first question arrives
	KindText       = "text"       // a piece of the answer, Markdown
	KindTool       = "tool"       // the agent calls a tool
	KindToolResult = "toolResult" // what the tool answered
	KindDone       = "done"       // the turn ended; Failed when it ended in an error
	KindError      = "error"      // the conversation cannot go on
	KindExit       = "exit"       // the agent's process ended
)

// maxResultText bounds a tool result passed to the window: the agent has
// it whole, the window only shows it folded.
const maxResultText = 8 << 10

// Event is one thing for the window to draw, sent as events.AssistantEvent.
type Event struct {
	Session string          `json:"session"`
	Kind    string          `json:"kind"`
	Text    string          `json:"text,omitempty"`
	Tool    string          `json:"tool,omitempty"`
	ID      string          `json:"id,omitempty"`
	Input   json.RawMessage `json:"input,omitempty"`
	Failed  bool            `json:"failed,omitempty"`
}

// line is the part of a stream-json line Davish reads; anything else in
// it, and any line of another type, is skipped.
type line struct {
	Type            string   `json:"type"`
	Subtype         string   `json:"subtype"`
	Tools           []string `json:"tools"`
	ParentToolUseID *string  `json:"parent_tool_use_id"`
	Message         *struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

// Parse turns one stream-json line into events. A line that is not JSON,
// or of a type Davish does not know, gives none, so a newer Claude Code
// that adds kinds of line still works. An init line listing a tool that is
// not Davish's gives an error event: the switches did not take, and the
// session must stop.
func Parse(raw []byte) []Event {
	var l line
	if json.Unmarshal(raw, &l) != nil {
		return nil
	}
	// A sub-agent's lines: with no tools there should be none, and its
	// steps are not the answer.
	if l.ParentToolUseID != nil && *l.ParentToolUseID != "" {
		return nil
	}
	switch l.Type {
	case "system":
		if l.Subtype != "init" {
			return nil
		}
		for _, t := range l.Tools {
			if !strings.HasPrefix(t, ToolPrefix) {
				return []Event{{Kind: KindError, Text: "unexpected tool: " + t}}
			}
		}
		return []Event{{Kind: KindReady}}
	case "assistant":
		return assistantEvents(l)
	case "user":
		return resultEvents(l)
	case "result":
		e := Event{Kind: KindDone, Failed: l.IsError}
		if l.IsError {
			e.Text = clip(l.Result, 500)
		}
		return []Event{e}
	}
	return nil
}

func blocks(l line) []block {
	if l.Message == nil {
		return nil
	}
	var bs []block
	if json.Unmarshal(l.Message.Content, &bs) != nil {
		return nil
	}
	return bs
}

func assistantEvents(l line) []Event {
	var out []Event
	for _, b := range blocks(l) {
		switch b.Type {
		case "text":
			if b.Text != "" {
				out = append(out, Event{Kind: KindText, Text: b.Text})
			}
		case "tool_use":
			out = append(out, Event{
				Kind: KindTool, ID: b.ID, Tool: strings.TrimPrefix(b.Name, ToolPrefix), Input: b.Input,
			})
		}
	}
	return out
}

func resultEvents(l line) []Event {
	var out []Event
	for _, b := range blocks(l) {
		if b.Type != "tool_result" {
			continue
		}
		out = append(out, Event{
			Kind: KindToolResult, ID: b.ToolUseID, Failed: b.IsError, Text: clip(resultText(b.Content), maxResultText),
		})
	}
	return out
}

// resultText is a tool result's text, given as a string or as blocks.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []block
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		if p.Type == "text" {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// clip cuts s to at most n bytes on a character boundary.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// userLine is what Send writes to the agent's stdin for one question.
func userLine(text string) ([]byte, error) {
	b, err := json.Marshal(map[string]any{
		"type":    "user",
		"message": map[string]any{"role": "user", "content": text},
	})
	return append(b, '\n'), err
}
