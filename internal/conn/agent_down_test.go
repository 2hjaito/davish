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
