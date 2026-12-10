//go:build !windows

package conn

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/store"
)

// A link to a pipe or device would block every connect on the read.
func TestKeyFileSymlinkToPipeIsRefused(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(fifo, link); err != nil {
		t.Fatal(err)
	}
	_ = keyErr(t, link)
}

// When the key file cannot be used, connecting looks for its public key to
// ask the agent; that look holds to the same rules, so a pipe as the key or
// as its .pub does not leave the connect waiting for ever.
func TestAgentFallbackRefusesPipes(t *testing.T) {
	oldDial := agentDial
	agentDial = func() (io.ReadWriteCloser, error) { return nil, errors.New("no agent in this test") }
	t.Cleanup(func() { agentDial = oldDial })

	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	junk := filepath.Join(dir, "junk")
	if err := os.WriteFile(junk, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(junk+".pub", 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{fifo, junk} {
		done := make(chan error, 1)
		go func() {
			_, _, err := (&Manager{secrets: passphraseOnly("")}).authMethods(store.Server{Auth: store.AuthKey, KeyPath: p}, nil)
			done <- err
		}()
		select {
		case err := <-done:
			var ae *apperr.Error
			if !errors.As(err, &ae) || ae.Code != apperr.ConnKeyUnreadable {
				t.Errorf("%s: err = %v; want CONN_KEY_UNREADABLE", filepath.Base(p), err)
			}
		case <-time.After(3 * time.Second):
			t.Errorf("%s: connecting hangs on the agent fallback", filepath.Base(p))
		}
	}
}
