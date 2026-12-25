package assistant

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// A real Claude Code 2.1.280 run, two turns in one process, recorded with
// Args and a stand-in MCP server named davish (trimmed, ids kept).
func TestParseRecordedRun(t *testing.T) {
	f, err := os.Open("testdata/claude-2.1.280-tools.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // test
	var kinds []string
	var got []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		for _, e := range Parse(sc.Bytes()) {
			kinds = append(kinds, e.Kind)
			got = append(got, e)
		}
	}
	want := "ready tool toolResult text done ready text done"
	if strings.Join(kinds, " ") != want {
		t.Fatalf("kinds = %v\nwant    %s", kinds, want)
	}
	tool, res := got[1], got[2]
	var input struct{ Server string }
	_ = json.Unmarshal(tool.Input, &input)
	if tool.Tool != "disk_usage" || tool.ID == "" || input.Server != "web-1" {
		t.Errorf("tool = %+v", tool)
	}
	if res.ID != tool.ID || res.Failed || !strings.Contains(res.Text, "91%") {
		t.Errorf("result = %+v", res)
	}
	if !strings.Contains(got[3].Text, "91%") || got[4].Failed || got[6].Text != "ok" {
		t.Errorf("answers = %+v", got[3:])
	}
}

func TestParseRefusesOtherTools(t *testing.T) {
	ev := Parse([]byte(`{"type":"system","subtype":"init","tools":["mcp__davish__journal","Bash"]}`))
	if len(ev) != 1 || ev[0].Kind != KindError || !strings.Contains(ev[0].Text, "Bash") {
		t.Errorf("events = %+v", ev)
	}
	ev = Parse([]byte(`{"type":"system","subtype":"init","tools":["mcp__davishx__a"]}`))
	if len(ev) != 1 || ev[0].Kind != KindError {
		t.Errorf("look-alike prefix: %+v", ev)
	}
}

func TestParseSkips(t *testing.T) {
	for _, l := range []string{
		``, `not json`, `{"type":"rate_limit_event"}`, `{"type":"system","subtype":"compact"}`,
		`{"type":"something_new","message":{"content":[{"type":"text","text":"x"}]}}`,
		`{"type":"assistant","parent_tool_use_id":"toolu_1","message":{"content":[{"type":"text","text":"from a sub-agent"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"hm"}]}}`,
		`{"type":"assistant","message":{"content":"odd"}}`,
	} {
		if ev := Parse([]byte(l)); len(ev) != 0 {
			t.Errorf("%s → %+v", l, ev)
		}
	}
}

func TestParseResultError(t *testing.T) {
	ev := Parse([]byte(`{"type":"result","subtype":"error_during_execution","is_error":true,"result":"Invalid API key · Please run /login"}`))
	if len(ev) != 1 || ev[0].Kind != KindDone || !ev[0].Failed || !strings.Contains(ev[0].Text, "/login") {
		t.Errorf("events = %+v", ev)
	}
}

func TestParseToolResultForms(t *testing.T) {
	ev := Parse([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","content":"plain","is_error":true}]}}`))
	if len(ev) != 1 || ev[0].Text != "plain" || !ev[0].Failed {
		t.Errorf("string form: %+v", ev)
	}
	big := strings.Repeat("é", maxResultText)
	ev = Parse([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","content":[{"type":"text","text":"` + big + `"}]}]}}`))
	if len(ev) != 1 || len(ev[0].Text) > maxResultText+len("…") || !strings.HasSuffix(ev[0].Text, "…") {
		t.Errorf("clipped to %d bytes", len(ev[0].Text))
	}
}

func TestUserLineKeepsTheQuestionData(t *testing.T) {
	b, err := userLine("why\n\"quoted\" $(rm -rf /) `x`")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(b), "\n") != 1 || !strings.HasSuffix(string(b), "\n") {
		t.Errorf("not one line: %q", b)
	}
}
