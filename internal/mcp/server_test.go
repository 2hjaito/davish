package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func testServer() *Server {
	return &Server{
		Name: "davish", Version: "1.0.0", Instructions: "read-only",
		Tools: []Tool{
			{Name: "echo", Description: "says it back", Schema: map[string]any{"type": "object"},
				Call: func(_ context.Context, args json.RawMessage) (string, error) { return string(args), nil }},
			{Name: "broken", Description: "fails", Schema: map[string]any{"type": "object"},
				Call: func(context.Context, json.RawMessage) (string, error) { return "", errors.New("not connected") }},
		},
	}
}

// converse plays a recorded session and returns each answer by its id.
func converse(t *testing.T, s *Server, lines ...string) map[string]map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(context.Background(), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]any{}
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("answer is not JSON: %s", l)
		}
		id, _ := json.Marshal(m["id"])
		got[string(id)] = m
	}
	return got
}

func TestSession(t *testing.T) {
	got := converse(t, testServer(),
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"claude-code","version":"2"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"a":1}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"broken"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nope"}}`,
		`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":"p","method":"ping"}`,
		`not json`,
	)
	if len(got) != 8 { // 9 lines, one notification
		t.Fatalf("%d answers: %v", len(got), got)
	}
	init := got["1"]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-03-26" || init["instructions"] != "read-only" {
		t.Errorf("initialize = %v", init)
	}
	tools := got["2"]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 2 || tools[0].(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Errorf("tools/list = %v", tools)
	}
	text := func(id string) (string, bool) {
		r := got[id]["result"].(map[string]any)
		return r["content"].([]any)[0].(map[string]any)["text"].(string), r["isError"].(bool)
	}
	if s, isErr := text("3"); s != `{"a":1}` || isErr {
		t.Errorf("echo = %q %v", s, isErr)
	}
	if s, isErr := text("4"); s != "not connected" || !isErr {
		t.Errorf("broken = %q %v", s, isErr)
	}
	for id, code := range map[string]float64{"5": codeInvalidParams, "6": codeNoMethod, "null": codeParse} {
		if e, _ := got[id]["error"].(map[string]any); e == nil || e["code"] != code {
			t.Errorf("%s: error = %v, want %v", id, got[id], code)
		}
	}
	if got[`"p"`]["result"] == nil {
		t.Errorf("ping = %v", got[`"p"`])
	}
}

func TestUnknownVersionGetsOurs(t *testing.T) {
	got := converse(t, testServer(), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if v := got["1"]["result"].(map[string]any)["protocolVersion"]; v != ProtocolVersion {
		t.Errorf("version = %v", v)
	}
}

func TestClip(t *testing.T) {
	if Clip("short", 100) != "short" {
		t.Error("short text changed")
	}
	long := strings.Repeat("é", 1000) // two bytes each
	c := Clip(long, 301)
	if len(c) > 301 || !utf8.ValidString(c) || !strings.HasSuffix(c, "Davish sends]") {
		t.Errorf("clip = %d bytes, valid %v: %q", len(c), utf8.ValidString(c), c[len(c)-20:])
	}
}
