package conn

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
)

// savedPassword is a secret store holding only a password.
type savedPassword string

func (p savedPassword) Get(_ string, kind store.SecretKind) (string, error) {
	if kind == store.SecretPassword {
		return string(p), nil
	}
	return "", store.ErrNoSecret
}

// otpLogin asks for a one-time code and lets in only "123456".
func otpLogin(asked *atomic.Int32) func(ssh.KeyboardInteractiveChallenge) error {
	return func(ch ssh.KeyboardInteractiveChallenge) error {
		answers, err := ch("Two-factor", "Open your app.", []string{"Verification code: "}, []bool{false})
		if err != nil {
			return err
		}
		if asked != nil {
			asked.Add(1)
		}
		if len(answers) != 1 || answers[0] != "123456" {
			return errors.New("wrong code")
		}
		return nil
	}
}

// ADR 0059: a one-time code goes to the person, and their answer to the
// server.
func TestTheServersQuestionGoesToThePerson(t *testing.T) {
	m, emit := kiServer(t, store.AuthAgent, otpLogin(nil))
	emit.answer(func(p LoginPrompt) {
		if err := m.AnswerLoginPrompt(p.ID, []string{"123456"}); err != nil {
			t.Errorf("AnswerLoginPrompt = %v", err)
		}
	})
	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatalf("Connect = %v", err)
	}
	got := emit.gotPrompts()
	if len(got) != 1 {
		t.Fatalf("prompts = %+v", got)
	}
	p := got[0]
	if p.ServerID != "s" || p.Name != "Two-factor" || p.Instruction != "Open your app." ||
		len(p.Questions) != 1 || p.Questions[0].Text != "Verification code:" || p.Questions[0].Echo {
		t.Fatalf("prompt = %+v", p)
	}
}

func TestAWrongCodeIsALoginFailure(t *testing.T) {
	m, emit := kiServer(t, store.AuthAgent, otpLogin(nil))
	emit.answer(func(p LoginPrompt) { _ = m.AnswerLoginPrompt(p.ID, []string{"000000"}) })
	if err := m.Connect(context.Background(), "s"); code(err) != apperr.ConnAuthFailed {
		t.Fatalf("Connect = %v; want a login failure", err)
	}
}

// Canceling sends nothing: an empty answer would count as a failed try.
func TestCancelingAQuestionSendsNothing(t *testing.T) {
	var asked atomic.Int32
	m, emit := kiServer(t, store.AuthAgent, otpLogin(&asked))
	emit.answer(func(p LoginPrompt) { m.CancelLoginPrompt(p.ID) })
	if err := m.Connect(context.Background(), "s"); err == nil {
		t.Fatal("Connect succeeded after the question was canceled")
	}
	if asked.Load() != 0 {
		t.Error("an answer reached the server after the person canceled")
	}
}

// Disconnecting while the question is open ends the login the same way.
func TestDisconnectEndsAnOpenQuestion(t *testing.T) {
	var asked atomic.Int32
	m, emit := kiServer(t, store.AuthAgent, otpLogin(&asked))
	emit.answer(func(LoginPrompt) { go m.Disconnect("s") })
	done := make(chan error, 1)
	go func() { done <- m.Connect(context.Background(), "s") }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Connect succeeded after Disconnect")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the login kept waiting after Disconnect")
	}
	if asked.Load() != 0 {
		t.Error("an answer reached the server after Disconnect")
	}
}

// Nobody answers: the login ends at loginPromptWait, not at the handshake
// budget, and says the question timed out.
func TestAnUnansweredQuestionTimesOut(t *testing.T) {
	old := loginPromptWait
	loginPromptWait = time.Second // five times the handshake budget
	t.Cleanup(func() { loginPromptWait = old })
	var asked atomic.Int32
	m, _ := kiServer(t, store.AuthAgent, otpLogin(&asked))
	start := time.Now()
	err := m.Connect(context.Background(), "s")
	if code(err) != apperr.ConnLoginPromptTimeout {
		t.Fatalf("Connect = %v; want CONN_LOGIN_PROMPT_TIMEOUT", err)
	}
	if time.Since(start) < time.Second {
		t.Error("the login gave up before the question's time was up")
	}
	if asked.Load() != 0 {
		t.Error("an answer reached the server with nobody answering")
	}
}

// A saved password answers the password; the code after it is asked. Both
// in one round and in two.
func TestASavedPasswordAnswersOnlyThePassword(t *testing.T) {
	for _, tc := range []struct {
		name  string
		login func(ssh.KeyboardInteractiveChallenge) error
	}{
		{"two rounds", func(ch ssh.KeyboardInteractiveChallenge) error {
			a, err := ch("", "", []string{"Passwort: "}, []bool{false})
			if err != nil || len(a) != 1 || a[0] != "pw" {
				return errors.New("wrong password")
			}
			a, err = ch("", "", []string{"Verification code: "}, []bool{false})
			if err != nil || len(a) != 1 || a[0] != "123456" {
				return errors.New("wrong code")
			}
			return nil
		}},
		{"one round", func(ch ssh.KeyboardInteractiveChallenge) error {
			a, err := ch("", "", []string{"Password: ", "Duo passcode: "}, []bool{false, true})
			if err != nil || len(a) != 2 || a[0] != "pw" || a[1] != "123456" {
				return errors.New("wrong answers")
			}
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, emit := kiServer(t, store.AuthPassword, tc.login)
			m.secrets = savedPassword("pw")
			emit.answer(func(p LoginPrompt) { _ = m.AnswerLoginPrompt(p.ID, []string{"123456"}) })
			if err := m.Connect(context.Background(), "s"); err != nil {
				t.Fatalf("Connect = %v", err)
			}
			got := emit.gotPrompts()
			if len(got) != 1 || len(got[0].Questions) != 1 {
				t.Fatalf("prompts = %+v; want only the code asked", got)
			}
		})
	}
}

func TestAnAnswerForAGoneQuestionIsRefused(t *testing.T) {
	m, _ := kiServer(t, store.AuthAgent, otpLogin(nil))
	if err := m.AnswerLoginPrompt("nope", []string{"1"}); code(err) != apperr.NotFound {
		t.Fatalf("AnswerLoginPrompt = %v", err)
	}
}

func TestIsPasswordQuestion(t *testing.T) {
	for q, want := range map[string]bool{
		"Password: ": true, "Passwort:": true, "Mot de passe : ": true, "(u@h) Password:": true,
		"Verification code: ": false, "Passcode or option (1-3): ": false, "OTP:": false, "Enter PIN:": false,
	} {
		if got := isPasswordQuestion(q, false); got != want {
			t.Errorf("isPasswordQuestion(%q) = %v, want %v", q, got, want)
		}
	}
	if isPasswordQuestion("Password: ", true) {
		t.Error("a question shown as typed is not a password")
	}
}

// lastStatus waits for server s's status to settle on want.
func lastStatus(t *testing.T, l *checkLog, want State) Status {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		l.statusLog.mu.Lock()
		var last Status
		if n := len(l.statusLog.got); n > 0 {
			last = l.statusLog.got[n-1]
		}
		l.statusLog.mu.Unlock()
		if last.State == want {
			return last
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("status never reached %s; states = %v", want, l.states())
	return Status{}
}

// ADR 0059 §4: a login that needed the person is not redone on its own
// when the connection drops. One failure the UI shows with Reconnect, and
// no question pops up for someone who may not be there.
func TestADroppedInteractiveLoginWaitsForTheClick(t *testing.T) {
	m, emit := kiServer(t, store.AuthAgent, otpLogin(nil))
	emit.answer(func(p LoginPrompt) { _ = m.AnswerLoginPrompt(p.ID, []string{"123456"}) })
	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatalf("Connect = %v", err)
	}
	c, err := m.Client("s")
	if err != nil {
		t.Fatal(err)
	}
	c.Close() //nolint:errcheck,gosec // the drop under test

	st := lastStatus(t, emit, StateFailed)
	if st.Error == nil || st.Error.Code != apperr.ConnLoginAgain {
		t.Fatalf("status = %+v; want CONN_LOGIN_AGAIN", st)
	}
	if n := len(emit.gotPrompts()); n != 1 {
		t.Errorf("%d questions shown; the drop must not ask again on its own", n)
	}

	// The person clicks Reconnect: asked again, and in.
	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatalf("Connect after the drop = %v", err)
	}
	if n := len(emit.gotPrompts()); n != 2 {
		t.Errorf("%d questions shown; want one more for the new login", n)
	}
}

// A login with nothing to answer still reconnects on its own.
func TestADroppedLoginWithNoQuestionReconnects(t *testing.T) {
	m, emit := kiServer(t, store.AuthAgent, func(ch ssh.KeyboardInteractiveChallenge) error {
		_, err := ch("", "Welcome.", nil, nil)
		return err
	})
	if err := m.Connect(context.Background(), "s"); err != nil {
		t.Fatalf("Connect = %v", err)
	}
	c, _ := m.Client("s")
	c.Close() //nolint:errcheck,gosec // the drop under test
	lastStatus(t, emit, StateReconnecting)
	lastStatus(t, emit, StateConnected)
}
