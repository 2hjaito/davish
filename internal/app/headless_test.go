package app

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// The Wails runtime aborts the process when it gets a context without a
// webview, so on the phone's headless core every dialog or Quit must go
// through desktop(), which answers DESKTOP_ONLY instead.
func TestWailsRuntimeOnlyThroughDesktop(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	bad := regexp.MustCompile(`runtime\.[A-Z]\w*\(a\.ctx`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f) //nolint:gosec // this package's own sources
		if err != nil {
			t.Fatal(err)
		}
		if m := bad.Find(b); m != nil {
			t.Errorf("%s calls %s: use a.desktop() for the Wails context", f, m)
		}
	}
}

func TestDesktopIsRefusedWithoutWails(t *testing.T) {
	_, err := (&App{}).desktop()
	if ae, ok := errors.AsType[*apperr.Error](err); !ok || ae.Code != apperr.DesktopOnly {
		t.Fatalf("err = %v, want DESKTOP_ONLY", err)
	}
}

func TestEventsOptionReceivesEvents(t *testing.T) {
	type ev struct {
		name    string
		payload any
	}
	var got []ev
	a := &App{events: func(name string, payload any) { got = append(got, ev{name, payload}) }}
	emitter{a}.Emit("conn:status", 7)
	if len(got) != 1 || got[0].name != "conn:status" || got[0].payload != 7 {
		t.Fatalf("got %v", got)
	}
}
