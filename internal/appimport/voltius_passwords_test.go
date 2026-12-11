package appimport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

// pwExport covers each rule for picking a connection's password (#459).
// Every value is a dummy marker, not a secret.
//
//nolint:gosec // dummy markers, not credentials
const pwExport = `{"version":1,
 "connections":[
  {"_eid":"own","name":"own","host":"own.example","auth_type":"password","password":"SECRET-MARKER-own"},
  {"_eid":"idn","name":"idn","host":"idn.example","auth_type":"password","password":"SECRET-MARKER-ignored","_identity_eid":"i1"},
  {"_eid":"ref","name":"ref","host":"ref.example","auth_type":"password","password":"SECRET-MARKER-ignored2","_identity_eid":"r1"},
  {"_eid":"emptyid","name":"emptyid","host":"e.example","auth_type":"password","password":"SECRET-MARKER-ignored3","_identity_eid":"i2"},
  {"_eid":"key","name":"key","host":"key.example","auth_type":"key","password":"SECRET-MARKER-keyconn"},
  {"_eid":"none","name":"none","host":"none.example","auth_type":"password"},
  {"name":"noeid","host":"noeid.example","auth_type":"password","password":"SECRET-MARKER-noeid"}],
 "identities":[{"_eid":"i1","username":"ops","password":"SECRET-MARKER-id"},{"_eid":"i2","username":"ops2"}],
 "identityRefs":[{"_eid":"r1","name":"r","username":"refuser"}]}`

// pwFiles writes pwExport plain and encrypted; the passphrase for the
// encrypted one is voltiusPass.
func pwFiles(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"plain":     writeFile(t, "plain.json", []byte(pwExport)),
		"encrypted": writeFile(t, "enc.json", encryptVoltius(t, []byte(pwExport), voltiusPass)),
	}
}

func loadPw(t *testing.T, kind, path string, withPasswords bool) Sessions {
	t.Helper()
	pass := ""
	if kind == "encrypted" {
		pass = voltiusPass
	}
	found, err := LoadVoltius(path, pass, withPasswords)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func revealed(s Session) string {
	if s.password == nil {
		return ""
	}
	return s.password.reveal()
}

func TestVoltiusPasswords(t *testing.T) {
	for kind, path := range pwFiles(t) {
		found := loadPw(t, kind, path, true)
		if !found.Passwords {
			t.Errorf("%s: Passwords = false", kind)
		}
		want := map[string]string{
			"own":       "SECRET-MARKER-own",
			"idn":       "SECRET-MARKER-id", // the identity's, as Voltius uses it
			"ref":       "",                 // an identity left out of the export
			"emptyid":   "",                 // the identity has none: no fallback
			"key":       "",                 // not a password login
			"none":      "",
			"voltius-6": "SECRET-MARKER-noeid", // no _eid: matched by position
		}
		for id, pw := range want {
			s := vSession(t, found, id)
			if got := revealed(s); got != pw {
				t.Errorf("%s %s: password %q, want %q", kind, id, got, pw)
			}
			if s.PasswordImported != (pw != "") {
				t.Errorf("%s %s: PasswordImported = %v", kind, id, s.PasswordImported)
			}
			wantNote := s.Password && pw == ""
			if slices.Contains(s.Notes, NotePassword) != wantNote {
				t.Errorf("%s %s: notes %v, want the password note: %v", kind, id, s.Notes, wantNote)
			}
		}
	}
}

func TestVoltiusPasswordsOff(t *testing.T) {
	for kind, path := range pwFiles(t) {
		found := loadPw(t, kind, path, false)
		if found.Passwords {
			t.Errorf("%s: Passwords = true", kind)
		}
		for _, s := range found.Sessions {
			if s.password != nil || s.PasswordImported {
				t.Errorf("%s %s: a password was read with the box off", kind, s.ID)
			}
		}
		for _, id := range []string{"own", "ref", "none"} {
			if s := vSession(t, found, id); !slices.Equal(s.Notes, []string{NotePassword}) {
				t.Errorf("%s %s: notes %v", kind, id, s.Notes)
			}
		}
	}
}

func TestVoltiusPasswordsHidden(t *testing.T) {
	check := func(what, s string) {
		t.Helper()
		if strings.Contains(s, "SECRET-MARKER") {
			t.Errorf("%s shows a password: %s", what, s)
		}
	}
	for kind, path := range pwFiles(t) {
		found := loadPw(t, kind, path, true)
		out, err := json.Marshal(List(found, nil, "me"))
		if err != nil {
			t.Fatal(err)
		}
		check(kind+" listing", string(out))
		for _, verb := range []string{"%v", "%+v", "%#v"} {
			check(kind+" sessions "+verb, fmt.Sprintf(verb, found))
		}
		s := vSession(t, found, "own")
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
			check(kind+" password "+verb, fmt.Sprintf(verb, s.password))
			check(kind+" session "+verb, fmt.Sprintf(verb, s))
		}
		var buf bytes.Buffer
		slog.New(slog.NewTextHandler(&buf, nil)).Info("x", "s", s, "p", s.password)
		slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "s", s, "p", s.password)
		check(kind+" slog", buf.String())
		pj, err := json.Marshal(s.password)
		if err != nil || string(pj) != "null" {
			t.Errorf("%s: password as JSON = %s, %v", kind, pj, err)
		}
	}
}
