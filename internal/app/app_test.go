package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"davish/internal/apperr"
)

func TestErrorFormatterLogsUnclassified(t *testing.T) {
	var buf bytes.Buffer
	format := ErrorFormatter(&App{log: slog.New(slog.NewTextHandler(&buf, nil))})

	got := format(errors.New("disk on fire"))
	if p := decoded(t, got); p.Code != apperr.Internal {
		t.Fatalf("got %#v, want an Internal apperr", got)
	}
	if !strings.Contains(buf.String(), "disk on fire") {
		t.Fatalf("log %q lacks the cause", buf.String())
	}

	buf.Reset()
	format(apperr.New(apperr.InvalidInput, "bad"))
	if buf.Len() != 0 {
		t.Fatalf("logged a classified error: %q", buf.String())
	}
}

// The Wails runtime rejects with new Error(payload), which keeps only text:
// an object arrives as "[object Object]" and its code is lost, so the
// frontend never sees SUDO_PASSWORD_REQUIRED and never asks for the
// password. The payload must be text the frontend can read the code from.
func TestErrorFormatterSendsTheCodeAsText(t *testing.T) {
	format := ErrorFormatter(&App{log: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))})

	got := decoded(t, format(fmt.Errorf("read: %w", apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password"))))
	if got.Code != apperr.SudoPasswordRequired || got.Message != "sudo asks for a password" {
		t.Fatalf("got %+v", got)
	}
}

// decoded is the {code, message} a formatted error carries, failing unless
// it is JSON text.
func decoded(t *testing.T, payload any) apperr.Error {
	t.Helper()
	s, ok := payload.(string)
	if !ok {
		t.Fatalf("payload is %T, want a string: Wails sends anything else as [object Object]", payload)
	}
	var e apperr.Error
	if err := json.Unmarshal([]byte(s), &e); err != nil {
		t.Fatalf("payload %q is not JSON: %v", s, err)
	}
	return e
}

func TestOllamaDeleteLineIsTheRequestShown(t *testing.T) {
	got, err := (&App{}).OllamaDeleteLine("127.0.0.1", 11435, "llama3.2:3b")
	if err != nil {
		t.Fatal(err)
	}
	if want := `curl -X DELETE http://127.0.0.1:11435/api/delete -d '{"model":"llama3.2:3b"}'`; got != want {
		t.Fatalf("got %s", got)
	}
}

func TestOpenSSHKnownHostsPerSystem(t *testing.T) {
	const sys = "/etc/ssh/ssh_known_hosts"
	for _, tc := range []struct {
		goos, home string
		want       []string
	}{
		{"windows", `C:\Users\u`, []string{filepath.Join(`C:\Users\u`, ".ssh", "known_hosts")}},
		{"windows", "", nil},
		{"linux", "/home/u", []string{filepath.Join("/home/u", ".ssh", "known_hosts"), sys}},
		{"darwin", "/Users/u", []string{filepath.Join("/Users/u", ".ssh", "known_hosts"), sys}},
		{"linux", "", []string{sys}},
		{"darwin", "", []string{sys}},
	} {
		if got := opensshKnownHosts(tc.goos, tc.home); !slices.Equal(got, tc.want) {
			t.Errorf("%s, %q: got %q, want %q", tc.goos, tc.home, got, tc.want)
		}
	}
}
