package appimport

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"

	"davish/internal/apperr"
)

// voltiusPass is a throwaway test vector, not a secret.
const voltiusPass = "test-only-passphrase"

func voltiusPlain(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/voltius/export.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func writeFile(t *testing.T, name string, body []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, body, 0o600); err != nil { //nolint:gosec // a path under t.TempDir()
		t.Fatal(err)
	}
	return p
}

// encryptVoltius builds the voltius-encrypted v2 envelope for plain.
func encryptVoltius(t *testing.T, plain []byte, passphrase string) []byte {
	t.Helper()
	salt := make([]byte, 16)
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	for _, b := range [][]byte{salt, nonce} {
		if _, err := rand.Read(b); err != nil {
			t.Fatal(err)
		}
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, 100000, 32)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]any{
		"type": "voltius-encrypted", "version": 2, "cipher": "xchacha20poly1305",
		"salt":  base64.StdEncoding.EncodeToString(salt),
		"nonce": base64.StdEncoding.EncodeToString(nonce),
		"data":  base64.StdEncoding.EncodeToString(aead.Seal(nil, nonce, plain, nil)),
	}
	out, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func loadVoltiusFixture(t *testing.T) Sessions {
	t.Helper()
	found, err := LoadVoltius(writeFile(t, "export.json", voltiusPlain(t)), "", false)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func vSession(t *testing.T, found Sessions, id string) Session {
	t.Helper()
	for _, s := range found.Sessions {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no session %q", id)
	return Session{}
}

func TestLoadVoltius(t *testing.T) {
	found := loadVoltiusFixture(t)
	type want struct {
		name, group, user string
		port              int
		password          bool
		jump, notes       []string
	}
	cases := map[string]want{
		"c0": {name: "bastion", group: "Prod", user: "admin", port: 22, password: true, notes: []string{NotePassword}},
		"c1": {name: "db", group: "Prod / EU", user: "deploy", port: 22, notes: []string{NoteKeyInApp, NoteKnock, NoteTunnel}},
		"c2": {name: "web", group: "Prod / EU", user: "root", port: 2222, jump: []string{"hop/c2/0", "c0"}, notes: []string{NoteKeyInApp, NoteProxy}},
		"c6": {name: "nb", user: "x", port: 22, notes: []string{NoteNetbird}},
	}
	for id, w := range cases {
		s := vSession(t, found, id)
		if s.Name != w.name || s.Group != w.group || s.User != w.user || s.Port != w.port || s.Password != w.password ||
			!slices.Equal(s.Jump, w.jump) || !slices.Equal(s.Notes, w.notes) {
			t.Errorf("%s = %+v, want %+v", id, s, w)
		}
	}
	vSession(t, found, "c5")
	wantHops := []Session{{ID: "hop/c2/0", Name: "edge.example.com", Address: "edge.example.com", User: "edge-ops", Port: 22}}
	if !slices.EqualFunc(found.Hops, wantHops, func(a, b Session) bool {
		return a.ID == b.ID && a.Name == b.Name && a.Address == b.Address && a.User == b.User && a.Port == b.Port
	}) {
		t.Errorf("hops = %+v", found.Hops)
	}
	wantSkipped := []Skipped{{Name: "switch console", Reason: SkipProtocol}, {Name: "files", Reason: SkipProtocol}}
	if !slices.Equal(found.Skipped, wantSkipped) {
		t.Errorf("skipped = %+v", found.Skipped)
	}
}

func TestListVoltius(t *testing.T) {
	l := List(loadVoltiusFixture(t), nil, "me")
	if !slices.Contains(l.Skipped, Skipped{Name: "web_legacy", Reason: SkipBadHost, Detail: "web_01.internal"}) {
		t.Errorf("skipped = %+v", l.Skipped)
	}
	if c := byID(t, l, "c2"); c.Via != "edge.example.com, bastion" {
		t.Errorf("via = %q", c.Via)
	}
}

func TestLoadVoltiusEncrypted(t *testing.T) {
	plain := loadVoltiusFixture(t)
	enc := encryptVoltius(t, voltiusPlain(t), voltiusPass)
	path := writeFile(t, "export.json", enc)

	got, err := LoadVoltius(path, voltiusPass, false)
	if err != nil {
		t.Fatal(err)
	}
	got.Path = plain.Path
	if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", plain) {
		t.Errorf("encrypted result differs from plain:\n%+v\n%+v", got, plain)
	}
	for pass, code := range map[string]apperr.Code{
		"wrong-passphrase": apperr.ImportPassphraseWrong,
		"":                 apperr.ImportPassphraseNeeded,
	} {
		_, err := LoadVoltius(path, pass, false)
		if !isCode(err, code) {
			t.Errorf("passphrase %q: err = %v, want %s", pass, err, code)
		}
	}
	v3 := strings.Replace(string(enc), `"version":2`, `"version":3`, 1)
	if _, err := LoadVoltius(writeFile(t, "v3.json", []byte(v3)), voltiusPass, false); !isCode(err, apperr.ImportFormatUnknown) {
		t.Errorf("version 3: err = %v", err)
	}
	bad := strings.Replace(string(enc), `"salt":"`, `"salt":"AA`, 1)
	if _, err := LoadVoltius(writeFile(t, "bad.json", []byte(bad)), voltiusPass, false); !isCode(err, apperr.ImportPassphraseWrong) {
		t.Errorf("bad salt: err = %v", err)
	}
}

func isCode(err error, code apperr.Code) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Code == code
}

func TestVoltiusNoSecrets(t *testing.T) {
	enc := writeFile(t, "enc.json", encryptVoltius(t, voltiusPlain(t), voltiusPass))
	plain := writeFile(t, "plain.json", voltiusPlain(t))
	check := func(what, s string, given ...string) {
		if strings.Contains(s, "SECRET-MARKER") || strings.Contains(s, voltiusPass) {
			t.Errorf("%s leaks a secret: %s", what, s)
		}
		for _, g := range given {
			if g != "" && strings.Contains(s, g) {
				t.Errorf("%s echoes the passphrase it was given: %s", what, s)
			}
		}
	}
	for _, c := range []struct{ path, pass string }{{plain, ""}, {enc, voltiusPass}} {
		found, err := LoadVoltius(c.path, c.pass, false)
		if err != nil {
			t.Fatal(err)
		}
		out, err := json.Marshal(List(found, nil, "me"))
		if err != nil {
			t.Fatal(err)
		}
		check("listing", string(out))
		check("%#v", fmt.Sprintf("%#v", found))
	}
	for _, c := range []struct{ path, pass string }{{enc, voltiusPass + "-x"}, {enc, ""}} {
		_, err := LoadVoltius(c.path, c.pass, false)
		if err == nil {
			t.Fatal("expected an error")
		}
		check("error", err.Error(), c.pass)
	}
}

func TestLoadVoltiusUnknown(t *testing.T) {
	for name, body := range map[string]string{
		"settings": `{"version":1,"settings":{}}`,
		"array":    `[]`,
		"csv":      "name,host,port,username,auth_type,tags\nweb,10.0.0.1,22,root,password,\n",
		"v2":       `{"version":2,"connections":[]}`,
		"cipher":   `{"type":"voltius-encrypted","version":2,"cipher":"aes"}`,
	} {
		if _, err := LoadVoltius(writeFile(t, "x.json", []byte(body)), voltiusPass, false); !isCode(err, apperr.ImportFormatUnknown) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	big := writeFile(t, "big.json", make([]byte, maxVoltiusFile+1))
	if _, err := LoadVoltius(big, "", false); !isCode(err, apperr.InvalidInput) {
		t.Errorf("big: err = %v", err)
	}
}

func TestVoltiusRepeatedEIDHops(t *testing.T) {
	body := `{"version":1,"connections":[
	{"_eid":"x","name":"a","host":"a.example","jump_hosts":[{"host":"edge1.example"}]},
	{"_eid":"x","name":"b","host":"b.example","jump_hosts":[{"host":"edge2.example"}]}]}`
	found, err := LoadVoltius(writeFile(t, "dup.json", []byte(body)), "", false)
	if err != nil {
		t.Fatal(err)
	}
	l := List(found, nil, "me")
	var got *Candidate
	for i := range l.Sessions {
		if l.Sessions[i].ID == "x#2" {
			got = &l.Sessions[i]
		}
	}
	if got == nil {
		t.Fatalf("no session x#2 in %+v", l.Sessions)
	}
	if !strings.Contains(got.Via, "edge2") || strings.Contains(got.Via, "edge1") {
		t.Errorf("x#2 Via = %q, want edge2 only", got.Via)
	}
}
