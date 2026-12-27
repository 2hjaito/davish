package conn

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
)

// A key that needs a passphrase, no passphrase saved, and an agent that did
// not answer: the honest error is about the agent, not about a missing secret.
// Connect all runs four attempts at once, and an agent that misses one of them
// used to come back as "no password or passphrase saved" for a server whose
// key the agent holds — and the next press connected it (#666).
func TestAuthKeyWithUnreachableAgentBlamesTheAgent(t *testing.T) {
	oldDial := agentDial
	agentDial = func() (io.ReadWriteCloser, error) { return nil, errors.New("no agent in this test") }
	t.Cleanup(func() { agentDial = oldDial })
	oldDown := agentDownRetry
	agentDownRetry = 0
	t.Cleanup(func() { agentDownRetry = oldDown })

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte("correct horse"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}

	m := &Manager{secrets: passphraseOnly("")}
	_, _, err = m.authMethods(store.Server{ID: "s", Auth: store.AuthKey, KeyPath: path}, &signWatch{})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.ConnAgentUnavailable {
		t.Fatalf("err = %v; want CONN_AGENT_UNAVAILABLE", err)
	}
}

// The Windows agent's pipe answers "All pipe instances are busy." to every
// client but one, and Connect all asks four times at once. That is a queue to
// wait in, not a failure to report (#666).
func TestAgentDialWaitsOutABusyPipe(t *testing.T) {
	oldDial, oldPause := agentDial, agentBusyPause
	agentBusyPause = 0
	t.Cleanup(func() { agentDial, agentBusyPause = oldDial, oldPause })

	var tries int
	agentDial = func() (io.ReadWriteCloser, error) {
		tries++
		if tries < 3 {
			return nil, errors.New("open " + `\\.\pipe\openssh-ssh-agent` + ": All pipe instances are busy.")
		}
		return nil, errors.New("no agent in this test")
	}
	if _, err := agentDialWaited(); err == nil || pipeBusy(err) {
		t.Fatalf("err = %v; want the last non-busy error", err)
	}
	if tries != 3 {
		t.Fatalf("dialed %d times; want 3 — a busy pipe is retried, another error is not", tries)
	}

	// A pipe that is not there at all is not worth waiting five seconds for.
	tries = 0
	agentDial = func() (io.ReadWriteCloser, error) {
		tries++
		return nil, errors.New("open " + `\\.\pipe\openssh-ssh-agent` + ": The system cannot find the file specified.")
	}
	if _, err := agentDialWaited(); err == nil {
		t.Fatal("want an error")
	}
	if tries != 1 {
		t.Fatalf("dialed %d times; want 1", tries)
	}
}

// With the key file itself unreadable, nothing is known about the agent's
// keys, and the key's own error stands.
func TestAuthKeyUnreadableStaysKeyUnreadable(t *testing.T) {
	oldDial := agentDial
	agentDial = func() (io.ReadWriteCloser, error) { return nil, errors.New("no agent in this test") }
	t.Cleanup(func() { agentDial = oldDial })

	path := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(path, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}

	m := &Manager{secrets: passphraseOnly("")}
	_, _, err := m.authMethods(store.Server{ID: "s", Auth: store.AuthKey, KeyPath: path}, &signWatch{})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.ConnKeyUnreadable {
		t.Fatalf("err = %v; want CONN_KEY_UNREADABLE", err)
	}
}
