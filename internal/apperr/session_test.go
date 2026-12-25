package apperr

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestSession(t *testing.T) {
	// What OpenSSH answers past MaxSessions, as seen on the test server.
	openFailed := &ssh.OpenChannelError{Reason: ssh.ConnectionFailed, Message: "open failed"}
	prohibited := &ssh.OpenChannelError{Reason: ssh.Prohibited, Message: "administratively prohibited"}
	for _, tc := range []struct {
		name string
		err  error
		want Code
	}{
		{"MaxSessions reached", openFailed, ConnSessionLimit},
		{"prohibited", prohibited, ConnSessionLimit},
		{"wrapped", fmt.Errorf("new session: %w", openFailed), ConnSessionLimit},
		{"other refusal", &ssh.OpenChannelError{Reason: ssh.ResourceShortage}, ConnNotConnected},
		{"connection gone", io.EOF, ConnNotConnected},
	} {
		got := Session(tc.err)
		if got.Code != tc.want || !errors.Is(got, tc.err) {
			t.Errorf("%s: %v (cause kept: %v)", tc.name, got, errors.Is(got, tc.err))
		}
	}
}
