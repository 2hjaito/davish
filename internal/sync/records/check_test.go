package records

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func checkErr(t *testing.T, name string, it Item, want error) {
	t.Helper()
	if _, err := Check(it); !errors.Is(err, want) {
		t.Errorf("%s: err = %v, want %v", name, err, want)
	}
}

func withData(it Item, data string) Item {
	it.Data = json.RawMessage(data)
	return it
}

// Fields a server record must never carry are dropped on arrival, whatever
// the sender put in the data (spec 9 rules 1, 4).
func TestServerDropsMachineFields(t *testing.T) {
	it := serverItem(t)
	var m map[string]any
	if err := json.Unmarshal(it.Data, &m); err != nil {
		t.Fatal(err)
	}
	m["proxyTrust"] = "c0ffee"
	m["controlPath"] = "/tmp/cm.sock"
	m["distro"] = "ubuntu"
	m["password"] = "hunter2"
	m["version"] = 99
	m["updatedAt"] = "2099-01-01T00:00:00Z"
	m["deleted"] = true
	data, _ := json.Marshal(m)
	o, err := Check(withData(it, string(data)))
	if err != nil {
		t.Fatal(err)
	}
	s := o.Server
	if s.ProxyTrust != "" || s.ControlPath != "" || s.Distro != "" || s.Version != 0 || s.UpdatedAt != testStamp {
		t.Fatalf("machine fields came through: %+v", s)
	}
	// The proxy command itself travels; it is unconfirmed here (ADR 0031).
	if s.ProxyCommand == "" {
		t.Fatal("the proxy command was lost")
	}
}

func TestServerChecks(t *testing.T) {
	base := serverItem(t)
	var m map[string]any
	_ = json.Unmarshal(base.Data, &m)
	mutate := func(k string, v any) string {
		c := map[string]any{}
		for a, b := range m {
			c[a] = b
		}
		c[k] = v
		data, _ := json.Marshal(c)
		return string(data)
	}
	for name, data := range map[string]string{
		"id differs":       mutate("id", "fedcba9876543210"),
		"bad host":         mutate("host", "-oProxyCommand=sh"),
		"bad user":         mutate("user", "root;rm"),
		"bad port":         mutate("port", 70000),
		"bad auth":         mutate("auth", "magic"),
		"bad color":        mutate("color", "red"),
		"control chars":    mutate("proxyCommand", "nc %h %p\x1b[2J"),
		"jump to itself":   mutate("jumpID", "0123456789abcdef"),
		"not an object":    `["web-1"]`,
		"no data":          ``,
		"truncated":        `{"id":"0123456789abcdef"`,
		"string not obj":   `"x"`,
		"null":             `null`,
		"proxy plus jump":  mutate("jumpID", "aaaaaaaaaaaaaaaa"),
		"empty name":       mutate("name", ""),
		"name 65 chars":    mutate("name", strings.Repeat("n", 65)),
		"key without path": mutate("keyPath", ""),
	} {
		checkErr(t, name, withData(base, data), ErrInvalid)
	}
	bad := base
	bad.LocalID = "../../etc"
	checkErr(t, "bad local id", bad, ErrInvalid)
}

func TestCommonChecks(t *testing.T) {
	for name, edit := range map[string]func(*Item){
		"no stamp":       func(it *Item) { it.UpdatedAt = "" },
		"bad stamp":      func(it *Item) { it.UpdatedAt = "yesterday" },
		"no device":      func(it *Item) { it.DeviceID = "" },
		"bad device":     func(it *Item) { it.DeviceID = "dev ice" },
		"long device id": func(it *Item) { it.DeviceID = strings.Repeat("a", 65) },
	} {
		it := settingItem()
		edit(&it)
		checkErr(t, name, it, ErrInvalid)
	}
	checkErr(t, "unknown type", stamped(Item{Type: "layout", LocalID: "x"}), ErrUnknownType)
	checkErr(t, "empty type", stamped(Item{LocalID: "x"}), ErrUnknownType)
}

// Only settings on the allowlist travel; anything guarding the app, or sync
// itself, is refused (spec 9 rule 5).
func TestSettingAllowlist(t *testing.T) {
	for _, key := range []string{
		"lockAfter", "sudoPrompt", "sudoForgetAfter", "autoUpdate", "proxyTrust",
		"syncBeta", "sync", "startup", "terminalGpu", "settings", "snippets", "windows", "",
	} {
		it := stamped(Item{Type: TypeSetting, LocalID: key, Data: json.RawMessage(`{"key":"` + key + `","value":true}`)})
		checkErr(t, "key "+key, it, ErrInvalid)
	}
	base := settingItem()
	for name, data := range map[string]string{
		"key differs":  `{"key":"dockSize","value":"dark"}`,
		"no value":     `{"key":"theme"}`,
		"bad value":    `{"key":"theme","value":}`,
		"huge value":   `{"key":"theme","value":"` + strings.Repeat("x", 64<<10) + `"}`,
		"not object":   `"theme"`,
		"array object": `[{"key":"theme","value":"dark"}]`,
	} {
		checkErr(t, name, withData(base, data), ErrInvalid)
	}
	o, err := Check(withData(base, `{"key":"theme","value": { "a" : 1 },"extra":"dropped"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(o.Setting.Value) != `{"a":1}` {
		t.Fatalf("value = %s, want compact JSON", o.Setting.Value)
	}
}

func TestSnippetChecks(t *testing.T) {
	base := snippetItem()
	var m map[string]any
	_ = json.Unmarshal(base.Data, &m)
	mutate := func(k string, v any) string {
		c := map[string]any{}
		for a, b := range m {
			c[a] = b
		}
		c[k] = v
		data, _ := json.Marshal(c)
		return string(data)
	}
	for name, data := range map[string]string{
		"id differs":       mutate("id", "other"),
		"empty name":       mutate("name", ""),
		"long name":        mutate("name", strings.Repeat("n", 201)),
		"name newline":     mutate("name", "a\nb"),
		"empty command":    mutate("command", ""),
		"escape sequence":  mutate("command", "echo \x1b]52;c;ZXZpbA==\x07"),
		"NUL in command":   mutate("command", "ls\x00rm"),
		"long command":     mutate("command", strings.Repeat("x", 16<<10+1)),
		"bad server id":    mutate("serverID", "../x"),
		"alias upper":      mutate("alias", "Ngx"),
		"alias semicolon":  mutate("alias", ";ngx"),
		"alias too long":   mutate("alias", strings.Repeat("a", 33)),
		"empty tag":        mutate("tags", []string{""}),
		"too many tags":    mutate("tags", make([]string, 21)),
		"control in tag":   mutate("tags", []string{"a\tb"}),
		"tags not strings": mutate("tags", []int{1}),
	} {
		checkErr(t, name, withData(base, data), ErrInvalid)
	}
	// Multi-line commands with tabs are fine, and a command for every
	// server has an empty serverID.
	ok := mutate("command", "cd /srv\n\tmake deploy\r\n")
	var c map[string]any
	_ = json.Unmarshal([]byte(ok), &c)
	c["serverID"] = ""
	data, _ := json.Marshal(c)
	if _, err := Check(withData(base, string(data))); err != nil {
		t.Fatalf("multi-line command refused: %v", err)
	}
	bad := base
	bad.LocalID = "has space"
	checkErr(t, "bad local id", bad, ErrInvalid)
}

// Unknown fields inside a known type do not survive a round trip.
func TestUnknownFieldsDropped(t *testing.T) {
	it := withData(snippetItem(), `{"id":"k3j9x2m1lq8z0w","name":"n","command":"uptime","serverID":"","run":true,"autorun":"yes"}`)
	o, err := Check(it)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(o.Snippet)
	if strings.Contains(string(out), "run") {
		t.Fatalf("unknown field kept: %s", out)
	}
}

// The Editor's backup switch guards data: a .davish file carries it, sync
// neither sends it nor takes it.
func TestEditorBackupDoesNotSync(t *testing.T) {
	if Syncs("editorBackup") || !Syncs("theme") {
		t.Fatal("wrong settings sync")
	}
	for _, it := range FromSettings(map[string]string{"editorBackup": `"never"`, "theme": `"dark"`}) {
		if it.LocalID == "editorBackup" {
			t.Fatal("editorBackup was sent")
		}
	}
	it := stamped(Item{Type: TypeSetting, LocalID: "editorBackup", Data: []byte(`{"key":"editorBackup","value":"never"}`)})
	if _, err := Check(it); err == nil {
		t.Fatal("an editorBackup record was taken")
	}
}
