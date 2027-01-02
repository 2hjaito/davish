//go:build integration

package conn_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RFC 6238 codes are HMAC-SHA1
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
	"davish/internal/conn"
	"davish/internal/store"
	"davish/internal/testsshd"
)

// The throwaway login of test/sshd/otp.
const (
	otpPort     = 2225
	otpUser     = "otp"
	otpPassword = "davish-test-only"
	otpSeed     = "DAVISHTESTONLYAAAAAAAAAAAA"
)

// totp is the code an authenticator app shows for otpSeed now (RFC 6238).
func totp(t *testing.T) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(otpSeed)
	if err != nil {
		t.Fatal(err)
	}
	var step [8]byte
	binary.BigEndian.PutUint64(step[:], uint64(time.Now().Unix()/30)) //nolint:gosec // the clock is past 1970
	mac := hmac.New(sha1.New, key)
	mac.Write(step[:])
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at:at+4])&0x7fffffff)%1_000_000)
}

// person answers what a server asks at login, as the dialog does.
type person struct {
	answer func(conn.LoginPrompt)
	mu     sync.Mutex
	asked  []conn.LoginPrompt
}

func (p *person) Emit(_ string, payload any) {
	if q, ok := payload.(conn.LoginPrompt); ok {
		p.mu.Lock()
		p.asked = append(p.asked, q)
		p.mu.Unlock()
		go p.answer(q)
	}
}

func (p *person) questions() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for _, r := range p.asked {
		for _, q := range r.Questions {
			out = append(out, q.Text)
		}
	}
	return out
}

// otpManager is a manager with the PAM server saved, its password too when
// saved is set, and p at the keyboard.
func otpManager(t *testing.T, p *person, saved bool) (*conn.Manager, string) {
	t.Helper()
	dir := t.TempDir()
	secrets := store.NewSecrets(memKeyring{})
	st := store.New(dir, secrets)
	srv, err := st.Save(context.Background(), store.Server{
		Name: "otp sshd", Host: testsshd.Host, Port: otpPort, User: otpUser, Auth: store.AuthPassword,
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved {
		if err := secrets.Set(srv.ID, store.SecretPassword, otpPassword); err != nil {
			t.Fatal(err)
		}
	}
	hk := filepath.Join(dir, "known_hosts")
	line := knownhosts.Line([]string{knownhosts.Normalize(fmt.Sprintf("%s:%d", testsshd.Host, otpPort))}, testsshd.HostKey(t))
	if err := os.WriteFile(hk, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	m := conn.NewManager(st, secrets, conn.NewHostKeys(hk), p, log, conn.Options{})
	t.Cleanup(m.Close)
	return m, srv.ID
}

// The saved password answers PAM's password, and only the code is asked.
func TestPAMPasswordThenCode(t *testing.T) {
	p := &person{}
	m, id := otpManager(t, p, true)
	p.answer = func(q conn.LoginPrompt) { _ = m.AnswerLoginPrompt(q.ID, []string{totp(t)}) }
	if err := m.Connect(context.Background(), id); err != nil {
		t.Fatalf("Connect = %v (asked %q)", err, p.questions())
	}
	if got := p.questions(); len(got) != 1 || !strings.Contains(got[0], "Verification code") {
		t.Errorf("asked %q; want the code alone", got)
	}
	if out := run(t, m, id, "id -un"); strings.TrimSpace(out) != otpUser {
		t.Errorf("logged in as %q", out)
	}
}

// A wrong code is a failed login, and the saved password is never offered
// as the code.
func TestPAMWrongCode(t *testing.T) {
	p := &person{}
	m, id := otpManager(t, p, true)
	p.answer = func(q conn.LoginPrompt) { _ = m.AnswerLoginPrompt(q.ID, []string{"abcdef"}) }
	if err := m.Connect(context.Background(), id); code(err) != apperr.ConnAuthFailed {
		t.Fatalf("Connect = %v; want a login failure", err)
	}
}

// Canceling the code ends the login, without asking again.
func TestPAMCancel(t *testing.T) {
	p := &person{}
	m, id := otpManager(t, p, true)
	p.answer = func(q conn.LoginPrompt) { m.CancelLoginPrompt(q.ID) }
	if err := m.Connect(context.Background(), id); err == nil {
		t.Fatal("Connect succeeded after the code was canceled")
	}
	if got := p.questions(); len(got) != 1 {
		t.Errorf("asked %q; want one question", got)
	}
}
