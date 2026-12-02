//go:build !windows

package puttyimport

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadReadsSessionFiles(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".putty", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"prod%20web":         "Protocol=ssh\nHostName=web.dangth.dev\nUserName=deploy\nPortNumber=2222\nProxyPassword=never-read\n",
		"switch":             "Protocol=telnet\nHostName=10.0.0.2\n",
		"Default%20Settings": "HostName=\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sessions) != 1 || got.Sessions[0].Name != "prod web" || got.Sessions[0].Port != 2222 || got.Sessions[0].User != "deploy" {
		t.Errorf("sessions = %+v", got.Sessions)
	}
	if len(got.Skipped) != 1 || got.Skipped[0].Name != "switch" || got.Skipped[0].Reason != SkipProtocol {
		t.Errorf("skipped = %+v", got.Skipped)
	}
}

func TestLoadWithoutPuTTY(t *testing.T) {
	got, err := Load(t.TempDir())
	if err != nil || len(got.Sessions) != 0 || got.Sessions == nil || got.Skipped == nil {
		t.Errorf("got %+v, %v; want empty lists and no error", got, err)
	}
}
