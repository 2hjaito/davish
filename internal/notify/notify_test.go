package notify

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestValidate(t *testing.T) {
	good := []Channel{
		{Name: "telegram", Kind: Telegram, Fields: map[string]string{"TOKEN": "123:abc-XYZ_9", "CHAT_ID": "-100123"}},
		{Name: "zalo", Kind: Zalo, Fields: map[string]string{"TOKEN": "123456789:abc123xyz", "CHAT_ID": "abc.xyz"}},
		{Name: "ops", Kind: Discord, Fields: map[string]string{"URL": "https://discord.com/api/webhooks/1/x"}},
		{Name: "phone", Kind: Ntfy, Fields: map[string]string{"URL": "https://ntfy.sh/topic", "TOKEN": "tk_abc"}},
		{Name: "hook", Kind: Webhook, Fields: map[string]string{"URL": "https://example.com/h", "HEADER": "X-Key: s3cret"}},
		{Name: "wx", Kind: WeCom, Fields: map[string]string{"URL": "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=abc-123"}},
	}
	for _, c := range good {
		if err := c.Validate(); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
	}
	bad := []Channel{
		{Name: "all", Kind: Discord, Fields: map[string]string{"URL": "https://x.y/z"}},
		{Name: "Ops", Kind: Discord, Fields: map[string]string{"URL": "https://x.y/z"}},
		{Name: "a/b", Kind: Discord, Fields: map[string]string{"URL": "https://x.y/z"}},
		{Name: "x", Kind: "sms", Fields: map[string]string{}},
		{Name: "x", Kind: Telegram, Fields: map[string]string{"TOKEN": "123:abc"}},
		{Name: "x", Kind: Telegram, Fields: map[string]string{"TOKEN": "123:abc\"x", "CHAT_ID": "1"}},
		{Name: "x", Kind: Discord, Fields: map[string]string{"URL": "https://x.y/z\"\nurl = \"https://evil"}},
		{Name: "x", Kind: Discord, Fields: map[string]string{"URL": "file:///etc/passwd"}},
		{Name: "x", Kind: Webhook, Fields: map[string]string{"URL": "https://x.y", "HEADER": "X: a\nb"}},
		{Name: "x", Kind: Discord, Fields: map[string]string{"URL": "https://x.y/z", "EXTRA": "1"}},
	}
	for i, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("bad[%d] %+v passed", i, c)
		}
	}
}

func TestConfRoundTripAndMask(t *testing.T) {
	c := Channel{Name: "tg", Kind: Telegram, Fields: map[string]string{"TOKEN": "123456789:abcdefghij", "CHAT_ID": "42"}}
	got := parseConf("tg", c.conf())
	if got.Kind != Telegram || got.Fields["TOKEN"] != c.Fields["TOKEN"] || got.Fields["CHAT_ID"] != "42" {
		t.Fatalf("round trip = %+v", got)
	}
	m := c.Masked()
	if m.Fields["TOKEN"] == c.Fields["TOKEN"] || strings.Contains(m.Fields["TOKEN"], "abcdef") {
		t.Fatalf("token not masked: %q", m.Fields["TOKEN"])
	}
	if m.Fields["CHAT_ID"] != "42" {
		t.Fatalf("chat id masked: %q", m.Fields["CHAT_ID"])
	}
}

func TestVersionOfEmbeddedScript(t *testing.T) {
	if v := versionOf(script); v != ScriptVersion {
		t.Fatalf("embedded script version %d, want %d", v, ScriptVersion)
	}
	if versionOf([]byte("#!/bin/sh\necho mine\n")) != 0 {
		t.Fatal("a foreign script has a version")
	}
}

// sink is a fake bot API that records what it is sent.
type sink struct {
	mu     sync.Mutex
	paths  []string
	auth   []string
	bodies []string
	reply  string
	code   int
}

// set changes the answer, under the lock the handler reads it with.
func (s *sink) set(code int, reply string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code, s.reply = code, reply
}

func (s *sink) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.paths = append(s.paths, r.URL.Path)
	s.auth = append(s.auth, r.Header.Get("Authorization")+r.Header.Get("X-Key"))
	s.bodies = append(s.bodies, string(b))
	code, reply := s.code, s.reply
	s.mu.Unlock()
	if code == 0 {
		code = 200
	}
	w.WriteHeader(code)
	_, _ = io.WriteString(w, reply)
}

type env struct {
	t    *testing.T
	home string
	srv  *httptest.Server
	sink *sink
}

func newEnv(t *testing.T) *env {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the script is for Linux servers")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("no curl")
	}
	s := &sink{reply: `{"ok":true}`}
	e := &env{t: t, home: t.TempDir(), sink: s, srv: httptest.NewServer(s)}
	t.Cleanup(e.srv.Close)
	if err := os.MkdirAll(filepath.Join(e.home, channelsRel), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.home, "davish-notify"), script, 0o700); err != nil { //nolint:gosec // the script must run
		t.Fatal(err)
	}
	return e
}

func (e *env) channel(name, body string) {
	e.t.Helper()
	if err := os.WriteFile(filepath.Join(e.home, channelsRel, name+".conf"), []byte(body), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) run(stdin string, args ...string) (string, int) {
	e.t.Helper()
	cmd := exec.Command("sh", append([]string{filepath.Join(e.home, "davish-notify")}, args...)...) //nolint:gosec // test arguments
	cmd.Env = []string{
		"HOME=" + e.home,
		"PATH=" + os.Getenv("PATH"),
		"DAVISH_NOTIFY_TELEGRAM_API=" + e.srv.URL + "/tg",
		"DAVISH_NOTIFY_ZALO_API=" + e.srv.URL + "/zalo",
	}
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		e.t.Fatal(err)
	}
	return string(out), code
}

func TestScriptSendsEachKind(t *testing.T) {
	e := newEnv(t)
	e.channel("tg", "KIND=telegram\nTOKEN=111:secretTG\nCHAT_ID=42\n")
	e.channel("zl", "KIND=zalo\nTOKEN=222:secretZL\nCHAT_ID=abc.xyz\n")
	e.channel("dc", "KIND=discord\nURL="+e.srv.URL+"/discord/hook\n")
	e.channel("nt", "KIND=ntfy\nURL="+e.srv.URL+"/ntfy/topic\nTOKEN=tk_1\n")
	e.channel("wh", "KIND=webhook\nURL="+e.srv.URL+"/wh\nHEADER=X-Key: k1\n")
	e.channel("wx", "KIND=wecom\nURL="+e.srv.URL+"/wecom/send?key=k\n")
	msg := "Backup \"done\" \\ ok\n\tline two ✓ tiếng Việt\x01"
	if out, code := e.run("", "-c", "all", msg); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	s := e.sink
	want := []string{"/discord/hook", "/ntfy/topic", "/tg/bot111:secretTG/sendMessage", "/wh", "/wecom/send", "/zalo/bot222:secretZL/sendMessage"}
	if strings.Join(s.paths, " ") != strings.Join(want, " ") {
		t.Fatalf("paths = %v, want %v", s.paths, want)
	}
	clean := "Backup \"done\" \\ ok\n\tline two ✓ tiếng Việt"
	for i, b := range s.bodies {
		if s.paths[i] == "/ntfy/topic" {
			if b != clean {
				t.Errorf("ntfy body = %q", b)
			}
			if s.auth[i] != "Bearer tk_1" {
				t.Errorf("ntfy auth = %q", s.auth[i])
			}
			continue
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(b), &v); err != nil {
			t.Fatalf("%s: body is not JSON: %v\n%s", s.paths[i], err, b)
		}
		text, _ := v["text"].(string)
		if text == "" {
			text, _ = v["content"].(string)
		}
		if w, ok := v["text"].(map[string]any); ok && v["msgtype"] == "text" {
			text, _ = w["content"].(string)
		}
		if text != clean {
			t.Errorf("%s: text = %q, want %q", s.paths[i], text, clean)
		}
	}
	if s.auth[3] != "k1" {
		t.Errorf("webhook header = %q", s.auth[3])
	}
}

func TestScriptNeverRunsTheConfig(t *testing.T) {
	e := newEnv(t)
	marker := filepath.Join(e.home, "pwned")
	e.channel("x", "KIND=discord\nURL="+e.srv.URL+"/d\n$(touch "+marker+")\n`touch "+marker+"`\nKIND2=$(touch "+marker+")\n")
	if out, code := e.run("", "-c", "x", "hi"); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a line of the channel file ran a command")
	}
}

func TestScriptRefusesUnsafeValuesAndNames(t *testing.T) {
	e := newEnv(t)
	e.channel("q", "KIND=discord\nURL=https://x.y/z\" -o /tmp/x\n")
	if out, code := e.run("", "-c", "q", "hi"); code == 0 || !strings.Contains(out, "quote") {
		t.Fatalf("unsafe value sent: %d %s", code, out)
	}
	if _, code := e.run("", "-c", "../etc/passwd", "hi"); code == 0 {
		t.Fatal("a path as channel name was accepted")
	}
	if len(e.sink.paths) != 0 {
		t.Fatalf("something was sent: %v", e.sink.paths)
	}
}

func TestScriptFailureKeepsTheTokenOut(t *testing.T) {
	e := newEnv(t)
	e.sink.set(401, `{"ok":false,"description":"Unauthorized"}`)
	e.channel("tg", "KIND=telegram\nTOKEN=111:topSECRET\nCHAT_ID=42\n")
	out, code := e.run("", "-c", "tg", "hi")
	if code == 0 {
		t.Fatal("a refused message exited 0")
	}
	if strings.Contains(out, "topSECRET") {
		t.Fatalf("the token was printed: %s", out)
	}
	if !strings.Contains(out, "401") {
		t.Fatalf("no status in %q", out)
	}
	// WeCom says no with 200 and a non-zero errcode, yes with 0.
	e.sink.set(200, `{"errcode":93000,"errmsg":"invalid webhook url"}`)
	e.channel("wx", "KIND=wecom\nURL="+e.srv.URL+"/wecom\n")
	if _, code := e.run("", "-c", "wx", "hi"); code == 0 {
		t.Fatal("a WeCom errcode counted as sent")
	}
	e.sink.set(200, `{"errcode":0,"errmsg":"ok"}`)
	if out, code := e.run("", "-c", "wx", "hi"); code != 0 {
		t.Fatalf("errcode 0 failed: %s", out)
	}
	e.sink.set(200, `{"ok":false,"description":"Unauthorized"}`)
	// Zalo says no with 200 and "ok":false.
	e.channel("zl", "KIND=zalo\nTOKEN=222:x\nCHAT_ID=1\n")
	if _, code := e.run("", "-c", "zl", "hi"); code == 0 {
		t.Fatal("ok:false counted as sent")
	}
}

func TestScriptReadsStdinAndCuts(t *testing.T) {
	e := newEnv(t)
	e.channel("zl", "KIND=zalo\nTOKEN=222:x\nCHAT_ID=1\n")
	long := strings.Repeat("é", 1500) // 3000 bytes, over Zalo's 2000
	if out, code := e.run(long, "-c", "zl", "-"); code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	var v struct{ Text string }
	if err := json.Unmarshal([]byte(e.sink.bodies[0]), &v); err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(v.Text)); n == 0 || n > 2000 || !strings.HasPrefix(long, v.Text) {
		t.Fatalf("cut to %d runes, prefix %v", n, strings.HasPrefix(long, v.Text))
	}
	if _, code := e.run("", "-c", "zl", ""); code == 0 {
		t.Fatal("an empty message was accepted")
	}
}
