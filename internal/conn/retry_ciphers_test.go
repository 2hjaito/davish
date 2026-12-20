package conn

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"davish/internal/apperr"
)

// An old sshd aborts the key exchange and the connection comes back as a
// wrapped EOF, which is the only kind of failure the cipher retry may act on:
// a wrong password or an unreachable host must not be tried twice.
func TestHandshakeAborted(t *testing.T) {
	wrapped := apperr.Wrap(apperr.ConnUnreachable, "cannot reach the server",
		fmt.Errorf("ssh: handshake failed: %w", io.EOF))
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"handshake EOF, wrapped", wrapped, true},
		{"bare EOF", errors.New("ssh: handshake failed: EOF"), true},
		{"timeout waiting for the banner", errors.New("ssh: handshake failed: i/o timeout"), true},
		{"wrong password", apperr.New(apperr.ConnAuthFailed, "login failed"), false},
		{"unreachable", apperr.Wrap(apperr.ConnUnreachable, "cannot reach the server", errors.New("connection refused")), false},
		{"host key refused", apperr.New(apperr.ConnHostKeyChanged, "the host key changed"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := handshakeAborted(tt.err); got != tt.want {
				t.Errorf("handshakeAborted(%v) = %v; want %v", tt.err, got, tt.want)
			}
		})
	}
}
