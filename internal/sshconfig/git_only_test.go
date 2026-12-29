package sshconfig

import (
	"context"
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/store"
)

// A GitHub entry in ~/.ssh/config is a Git remote, not a server: imported, it
// sits in the list and the console never opens.
func TestLoadMarksGitRemotes(t *testing.T) {
	home := writeConfig(t, map[string]string{"config": `Host github.com
  HostName github.com
  User git
Host box
  HostName 10.0.0.9
  User deploy
`})
	hosts, err := Load(home, "me")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"github.com": true, "box": false}
	for _, h := range hosts {
		if got, ok := want[h.Alias]; ok && h.GitOnly != got {
			t.Errorf("%s: GitOnly = %v; want %v", h.Alias, h.GitOnly, got)
		}
	}
}

type nopSaver struct{}

func (nopSaver) Servers(context.Context) ([]store.Server, error) { return nil, nil }
func (nopSaver) Save(_ context.Context, s store.Server) (store.Server, error) {
	return s, nil
}

func TestImportRefusesGitRemote(t *testing.T) {
	home := writeConfig(t, map[string]string{"config": `Host github.com
  User git
`})
	hosts, err := Load(home, "me")
	if err != nil {
		t.Fatal(err)
	}
	added, err := Import(context.Background(), nopSaver{}, hosts, []string{"github.com"}, "me")
	if err == nil {
		t.Fatal("Import accepted a Git remote")
	}
	var e *apperr.Error
	if !errors.As(err, &e) || e.Code != apperr.InvalidInput {
		t.Errorf("code = %v; want InvalidInput", err)
	}
	if !strings.Contains(err.Error(), "no shell") {
		t.Errorf("message %q should say there is no shell", err)
	}
	if len(added) != 0 {
		t.Errorf("added %d servers; want none", len(added))
	}
}
