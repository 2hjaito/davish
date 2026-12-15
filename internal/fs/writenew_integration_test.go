//go:build integration

package fs_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"davish/internal/apperr"
)

func TestWriteNew(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	fill := func(s string) func(io.Writer) error {
		return func(w io.Writer) error { _, err := io.WriteString(w, s); return err }
	}

	if err := e.svc.WriteNew(ctx, e.id, e.path("users.json"), fill(`[{"id":1}]`)); err != nil {
		t.Fatal(err)
	}
	f, err := e.svc.Read(ctx, e.id, e.path("users.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(f.Data) != `[{"id":1}]` {
		t.Fatalf("content = %q", f.Data)
	}
	if mode := strings.TrimSpace(e.run(t, "stat -c %a "+e.path("users.json"))); mode != "600" {
		t.Fatalf("mode = %s, want 600", mode)
	}

	// A file already there is never replaced, and no part file is left.
	if _, err := e.svc.Write(ctx, e.id, e.path("kept.csv"), []byte("kept")); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.svc.WriteNew(ctx, e.id, e.path("kept.csv"), fill("new")), apperr.FSExists)
	if f, err := e.svc.Read(ctx, e.id, e.path("kept.csv")); err != nil || string(f.Data) != "kept" {
		t.Fatalf("kept.csv = %q, %v: WriteNew must not touch an existing file", f.Data, err)
	}

	// A failed fill leaves no file and no part file behind.
	boom := errors.New("boom")
	if err := e.svc.WriteNew(ctx, e.id, e.path("failed.sql"), func(w io.Writer) error {
		_, _ = io.WriteString(w, "partial")
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	got := strings.Fields(e.run(t, "ls -A "+e.dir))
	want := []string{"kept.csv", "users.json"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("folder holds %v, want %v", got, want)
	}
}
