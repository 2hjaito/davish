package appimport

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/store"
)

// fakeKeys is a keychain that records what it is given, or refuses it.
type fakeKeys struct {
	set   map[string]string
	calls int
	fail  bool
}

func (k *fakeKeys) Set(serverID string, kind store.SecretKind, value string) error {
	k.calls++
	if k.fail {
		return errors.New("the keychain is locked")
	}
	if k.set == nil {
		k.set = map[string]string{}
	}
	k.set[serverID+":"+string(kind)] = value
	return nil
}

func loadBody(t *testing.T, body string, withPasswords bool) Sessions {
	t.Helper()
	found, err := LoadVoltius(writeFile(t, "export.json", []byte(body)), "", withPasswords)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestImportPasswords(t *testing.T) {
	keys := &fakeKeys{}
	s := &memSaver{}
	added, err := Import(context.Background(), s, keys, loadBody(t, pwExport, true),
		[]string{"own", "idn", "key", "none"}, "me")
	if err != nil || len(added) != 4 {
		t.Fatalf("added %+v, err %v", added, err)
	}
	want := map[string]string{"srv-1:password": "SECRET-MARKER-own", "srv-2:password": "SECRET-MARKER-id"}
	if !maps.Equal(keys.set, want) {
		t.Errorf("keychain = %v, want %v", keys.set, want)
	}
}

func TestImportPasswordsJumpHost(t *testing.T) {
	body := `{"version":1,"connections":[
	 {"_eid":"bastion","name":"bastion","host":"bastion.example","username":"admin","auth_type":"password","password":"SECRET-MARKER-b"},
	 {"_eid":"inner","name":"inner","host":"10.0.0.5","username":"deploy","auth_type":"key",
	  "jump_hosts":[{"host":"bastion.example","port":22,"username":"admin","_connection_eid":"bastion"}]}]}`
	keys := &fakeKeys{}
	added, err := Import(context.Background(), &memSaver{}, keys, loadBody(t, body, true), []string{"inner"}, "me")
	if err != nil || len(added) != 2 || added[0].Name != "bastion" {
		t.Fatalf("added %+v, err %v", added, err)
	}
	if want := map[string]string{added[0].ID + ":password": "SECRET-MARKER-b"}; !maps.Equal(keys.set, want) {
		t.Errorf("keychain = %v, want %v", keys.set, want)
	}
}

func TestImportPasswordsSkipsSaved(t *testing.T) {
	s := &memSaver{list: []store.Server{{ID: "old", Name: "own", Host: "own.example", User: "me", Port: 22, Auth: store.AuthPassword}}}
	keys := &fakeKeys{}
	added, err := Import(context.Background(), s, keys, loadBody(t, pwExport, true), []string{"own"}, "me")
	if err != nil || len(added) != 0 {
		t.Fatalf("added %+v, err %v", added, err)
	}
	if keys.calls != 0 {
		t.Errorf("a saved server's keychain entry was written: %v", keys.set)
	}
}

func TestImportPasswordsAmbiguous(t *testing.T) {
	twin := func(a, b string) string {
		return `{"version":1,"connections":[
		 {"_eid":"a","name":"a","host":"twin.example","username":"u","auth_type":"password","password":"` + a + `"},
		 {"_eid":"b","name":"b","host":"twin.example","username":"u","auth_type":"password","password":"` + b + `"}]}`
	}
	keys := &fakeKeys{}
	added, err := Import(context.Background(), &memSaver{}, keys,
		loadBody(t, twin("SECRET-MARKER-a", "SECRET-MARKER-b"), true), []string{"a", "b"}, "me")
	if err != nil || len(added) != 1 {
		t.Fatalf("added %+v, err %v", added, err)
	}
	if keys.calls != 0 {
		t.Errorf("one of two different passwords was picked: %v", keys.set)
	}

	keys = &fakeKeys{}
	added, err = Import(context.Background(), &memSaver{}, keys,
		loadBody(t, twin("SECRET-MARKER-a", "SECRET-MARKER-a"), true), []string{"a", "b"}, "me")
	if err != nil || len(added) != 1 {
		t.Fatalf("added %+v, err %v", added, err)
	}
	if want := map[string]string{added[0].ID + ":password": "SECRET-MARKER-a"}; !maps.Equal(keys.set, want) {
		t.Errorf("keychain = %v, want %v", keys.set, want)
	}
}

func TestImportPasswordsKeychainFails(t *testing.T) {
	keys := &fakeKeys{fail: true}
	added, err := Import(context.Background(), &memSaver{}, keys, loadBody(t, pwExport, true), []string{"own"}, "me")
	if len(added) != 1 {
		t.Fatalf("added %+v: the servers must stay saved", added)
	}
	if !isCode(err, apperr.ImportPasswordsNotSaved) {
		t.Fatalf("err = %v, want %s", err, apperr.ImportPasswordsNotSaved)
	}
	if strings.Contains(err.Error(), "SECRET-MARKER") {
		t.Errorf("the error shows a password: %v", err)
	}
}

func TestImportPasswordsOffWritesNothing(t *testing.T) {
	keys := &fakeKeys{}
	added, err := Import(context.Background(), &memSaver{}, keys, loadBody(t, pwExport, false), []string{"own", "idn"}, "me")
	if err != nil || len(added) != 2 {
		t.Fatalf("added %+v, err %v", added, err)
	}
	if keys.calls != 0 {
		t.Errorf("passwords were saved with the box off: %v", keys.set)
	}

	s := &memSaver{}
	added, err = Import(context.Background(), s, nil, loadBody(t, pwExport, true), []string{"own"}, "me")
	if !isCode(err, apperr.Internal) || len(added) != 0 || s.n != 0 {
		t.Errorf("no keychain: added %+v, saved %d, err %v", added, s.n, err)
	}
}

func TestImportPasswordsSiblingWithout(t *testing.T) {
	// Same login, one without a password: Davish cannot tell whose server it
	// saves, so it sets none, even when only the one without is picked.
	body := `{"version":1,"connections":[
	 {"_eid":"a","name":"a","host":"db.example","username":"root","auth_type":"password","_identity_eid":"r1"},
	 {"_eid":"b","name":"b","host":"db.example","username":"root","auth_type":"password","password":"SECRET-MARKER-b"}],
	 "identityRefs":[{"_eid":"r1","name":"r","username":"root"}]}`
	keys := &fakeKeys{}
	added, err := Import(context.Background(), &memSaver{}, keys, loadBody(t, body, true), []string{"a"}, "me")
	if err != nil || len(added) != 1 {
		t.Fatalf("added %+v, err %v", added, err)
	}
	if keys.calls != 0 {
		t.Errorf("a's server got b's password: %v", keys.set)
	}
}

func TestImportPasswordsSameLoginOtherBastion(t *testing.T) {
	// root@db behind bastion-a has no password; root@db behind bastion-b has
	// one. Picking the first must not send the second's password there.
	body := `{"version":1,"connections":[
	 {"_eid":"da","name":"db-in-a","host":"db","username":"root","auth_type":"password",
	  "jump_hosts":[{"host":"bastion-a.example","port":22,"username":"jump"}]},
	 {"_eid":"db","name":"db-in-b","host":"db","username":"root","auth_type":"password","password":"SECRET-MARKER-b",
	  "jump_hosts":[{"host":"bastion-b.example","port":22,"username":"jump"}]}]}`
	keys := &fakeKeys{}
	added, err := Import(context.Background(), &memSaver{}, keys, loadBody(t, body, true), []string{"da"}, "me")
	if err != nil || len(added) != 2 {
		t.Fatalf("added %+v, err %v", added, err)
	}
	if keys.calls != 0 {
		t.Errorf("db-in-a got db-in-b's password: %v", keys.set)
	}
}

func TestListPasswordsMatchesImport(t *testing.T) {
	// The preview marks a password only where the import would save it.
	twin := func(a, b string) string {
		pw := func(v string) string {
			if v == "" {
				return ""
			}
			return `,"password":"` + v + `"`
		}
		return `{"version":1,"connections":[
		 {"_eid":"a","name":"a","host":"twin.example","username":"u","auth_type":"password"` + pw(a) + `},
		 {"_eid":"b","name":"b","host":"twin.example","username":"u","auth_type":"password"` + pw(b) + `},
		 {"_eid":"c","name":"c","host":"solo.example","username":"u","auth_type":"password","password":"SECRET-MARKER-c"}]}`
	}
	for name, c := range map[string]struct {
		a, b   string
		tagged bool
	}{
		"different": {"SECRET-MARKER-a", "SECRET-MARKER-b", false},
		"one empty": {"", "SECRET-MARKER-b", false},
		"same":      {"SECRET-MARKER-a", "SECRET-MARKER-a", true},
	} {
		l := List(loadBody(t, twin(c.a, c.b), true), nil, "me")
		for _, id := range []string{"a", "b"} {
			s := byID(t, l, id)
			if s.PasswordImported != c.tagged {
				t.Errorf("%s: %s PasswordImported = %v, want %v", name, id, s.PasswordImported, c.tagged)
			}
			if slices.Contains(s.Notes, NotePassword) == c.tagged {
				t.Errorf("%s: %s notes %v", name, id, s.Notes)
			}
		}
		if s := byID(t, l, "c"); !s.PasswordImported {
			t.Errorf("%s: c lost its password", name)
		}
	}
}
