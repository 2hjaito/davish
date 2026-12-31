package conn

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
)

// kiServer is a server that logs people in only by keyboard-interactive,
// running login on each attempt, as Bifröst does for OIDC and SAML (#781).
func kiServer(t *testing.T, auth store.AuthMethod, login func(ssh.KeyboardInteractiveChallenge) error) (*Manager, *checkLog) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("SSH_AUTH_SOCK", "")
	oldDial := agentDial
	agentDial = func() (io.ReadWriteCloser, error) { return nil, errors.New("no agent") }
	t.Cleanup(func() { agentDial = oldDial })

	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostSigner, _ := ssh.NewSignerFromKey(hostPriv)
	cfg := &ssh.ServerConfig{
		KeyboardInteractiveCallback: func(_ ssh.ConnMetadata, ch ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			if err := login(ch); err != nil {
				return nil, err
			}
			return &ssh.Permissions{}, nil
		},
	}
	return loginServer(t, cfg, hostSigner, auth)
}

const bifrostInstruction = "Please open https://idp.example.org/device?code=WXYZ-1234 in your browser\nand confirm the code WXYZ-1234."

// The flow of #781: one round with an instruction and no question, an empty
// answer at once, then the server waits for the browser (five times the
// usual budget here) and lets the person in.
func TestASignInLinkWithNoQuestionLogsIn(t *testing.T) {
	withLoginCheckWait(t, 5*time.Second)
	m, emit := kiServer(t, store.AuthAgent, func(ch ssh.KeyboardInteractiveChallenge) error {
		answers, err := ch("Authentication", bifrostInstruction, nil, nil)
		if err != nil || len(answers) != 0 {
			return errors.New("want an empty answer")
		}
		time.Sleep(time.Second)
		return nil
	})

	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatalf("Connect = %v", err)
	}
	got := emit.got()
	if len(got) != 1 || got[0].URL != "https://idp.example.org/device?code=WXYZ-1234" ||
		!strings.Contains(got[0].Message, "confirm the code WXYZ-1234") || !strings.Contains(got[0].Message, "Authentication") {
		t.Fatalf("login checks = %+v", got)
	}
}

// Several rounds in a row, each shown as it comes.
func TestSeveralRoundsWithNoQuestion(t *testing.T) {
	withLoginCheckWait(t, 5*time.Second)
	m, emit := kiServer(t, store.AuthAgent, func(ch ssh.KeyboardInteractiveChallenge) error {
		for _, step := range []string{"https://idp.example.org/one", "https://idp.example.org/two"} {
			if _, err := ch("", "Open "+step, nil, nil); err != nil {
				return err
			}
		}
		return nil
	})
	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatalf("Connect = %v", err)
	}
	if got := emit.got(); len(got) != 2 || got[0].URL != "https://idp.example.org/one" || got[1].URL != "https://idp.example.org/two" {
		t.Fatalf("login checks = %+v", got)
	}
}

// A question Davish has no answer for (a one-time code) ends the login, and
// no answer at all reaches the server: an empty one would count as a failed
// try. (With no key at all it reads as "no keys", as before.)
func TestAQuestionWithNoAnswerSendsNothing(t *testing.T) {
	var answered atomic.Bool
	m, emit := kiServer(t, store.AuthAgent, func(ch ssh.KeyboardInteractiveChallenge) error {
		answers, err := ch("", "", []string{"Verification code: "}, []bool{true})
		if err == nil {
			answered.Store(true)
			_ = answers
		}
		return errors.New("no")
	})

	err := m.Connect(context.Background(), "s")
	if c := code(err); c != apperr.ConnAuthFailed && c != apperr.ConnAgentUnavailable {
		t.Fatalf("Connect = %v; want a login failure", err)
	}
	if answered.Load() {
		t.Error("an answer was sent to a question Davish cannot answer")
	}
	if got := emit.got(); len(got) != 0 {
		t.Errorf("login checks = %+v", got)
	}
}

// Words with no link are not a sign-in: no dialog, and the login goes on.
func TestAnInstructionWithoutALinkIsNotShown(t *testing.T) {
	m, emit := kiServer(t, store.AuthAgent, func(ch ssh.KeyboardInteractiveChallenge) error {
		_, err := ch("", "Welcome.", nil, nil)
		return err
	})
	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatalf("Connect = %v", err)
	}
	if got := emit.got(); len(got) != 0 {
		t.Errorf("login checks = %+v", got)
	}
}
