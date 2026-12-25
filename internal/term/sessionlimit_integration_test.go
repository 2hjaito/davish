//go:build integration

package term_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/term"
	"davish/internal/testsshd"
)

// Past sshd's MaxSessions (10 by default) the server refuses one more
// session on the connection: that is CONN_SESSION_LIMIT, not a dropped
// connection, and closing a terminal makes room for the next.
func TestSessionLimitIsNamed(t *testing.T) {
	m, id := testsshd.Connect(t)
	svc := term.New(m, &screen{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	var open []string
	t.Cleanup(func() {
		for _, sid := range open {
			_ = svc.Close(sid)
		}
	})
	var limit error
	for range 30 {
		sid, err := svc.Start(ctx, id, 80, 24, false, "")
		if err != nil {
			limit = err
			break
		}
		open = append(open, sid)
	}
	var ae *apperr.Error
	if !errors.As(limit, &ae) || ae.Code != apperr.ConnSessionLimit {
		t.Fatalf("after %d terminals: %v", len(open), limit)
	}
	if len(open) == 0 {
		t.Fatal("no terminal opened at all")
	}

	if err := svc.Close(open[0]); err != nil {
		t.Fatal(err)
	}
	open = open[1:]
	deadline := time.Now().Add(5 * time.Second)
	for {
		sid, err := svc.Start(ctx, id, 80, 24, false, "")
		if err == nil {
			open = append(open, sid)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("no room after closing one: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
