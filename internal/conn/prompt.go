package conn

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"davish/internal/apperr"
	"davish/internal/events"
)

// LoginPrompt is the conn:login-prompt payload: a keyboard-interactive
// round (RFC 4256) with questions only the person can answer, such as a
// one-time code or a Duo choice (ADR 0059). Name and Instruction are the
// server's words, plain text; the UI says they come from the server.
type LoginPrompt struct {
	ID       string `json:"id"`
	ServerID string `json:"serverID"`
	// Host is the address that asks: a jump host's when a hop asks.
	Host        string           `json:"host"`
	Name        string           `json:"name"`
	Instruction string           `json:"instruction"`
	Questions   []PromptQuestion `json:"questions"`
}

// PromptQuestion is one question of a round. Echo false hides what is typed.
type PromptQuestion struct {
	Text string `json:"text"`
	Echo bool   `json:"echo"`
}

// loginPromptWait is how long a question waits for the person.
var loginPromptWait = 3 * time.Minute

// Caps on what a server may put in one round, and on one answer.
const (
	maxQuestions  = 8
	maxQuestion   = 512
	maxAnswerSize = 1024
)

// errPromptCanceled and errPromptExpired end a login whose question the
// person gave up on or left unanswered. Nothing is sent to the server.
var (
	errPromptCanceled = errors.New("the person canceled the login")
	errPromptExpired  = errors.New("the question the server asked was not answered in time")
)

// openPrompt is a question waiting for the person.
type openPrompt struct {
	server string
	reply  chan []string // nil: canceled
}

// askPerson shows one round to the person and waits for the answers. They
// go to the server and nowhere else: not logged, not kept.
func (m *Manager) askPerson(target, addr string, w *signWatch, name, instruction string, questions []string, echos []bool) ([]string, error) {
	if len(questions) > maxQuestions {
		return nil, errUnanswered
	}
	p := LoginPrompt{
		ID: promptID(), ServerID: target, Host: addr,
		Name: clip(name, maxQuestion), Instruction: clip(instruction, maxBanner),
		Questions: make([]PromptQuestion, len(questions)),
	}
	for i, q := range questions {
		p.Questions[i] = PromptQuestion{Text: clip(q, maxQuestion), Echo: i < len(echos) && echos[i]}
	}
	ch := make(chan []string, 1)
	m.promptMu.Lock()
	m.prompts[p.ID] = openPrompt{server: target, reply: ch}
	m.promptMu.Unlock()
	defer func() {
		m.promptMu.Lock()
		delete(m.prompts, p.ID)
		m.promptMu.Unlock()
	}()

	// The person's time, not the server's: the guard waits a little longer
	// than the question does, so the question ends first and says why.
	w.holdFor(loginPromptWait + 5*time.Second)
	m.log.Info("the server asks a question during login; waiting for the person", "server", target, "host", addr, "questions", len(questions))
	m.emit.Emit(events.ConnLoginPrompt, p)

	timer := time.NewTimer(loginPromptWait)
	defer timer.Stop()
	select {
	case answers, ok := <-ch:
		if !ok || answers == nil {
			m.log.Info("the login question was canceled", "server", target)
			return nil, errPromptCanceled
		}
		if w != nil {
			w.person.Store(true)
		}
		// The server gets base again to check the answers.
		w.extend(time.Now().Add(w.base))
		return answers, nil
	case <-timer.C:
		if w != nil {
			w.promptExpired.Store(true)
		}
		m.log.Warn("the login question was not answered in time", "server", target, "waited", loginPromptWait.String())
		return nil, errPromptExpired
	case <-m.root.Done():
		return nil, errPromptCanceled
	}
}

// AnswerLoginPrompt sends the person's answers to the question id. The
// count must match the questions asked; the answers are not logged.
func (m *Manager) AnswerLoginPrompt(id string, answers []string) error {
	for _, a := range answers {
		if len(a) > maxAnswerSize {
			return apperr.New(apperr.InvalidInput, "an answer is too long")
		}
	}
	m.promptMu.Lock()
	p, ok := m.prompts[id]
	delete(m.prompts, id)
	m.promptMu.Unlock()
	if !ok {
		return apperr.New(apperr.NotFound, "the server no longer waits for this answer")
	}
	if answers == nil {
		answers = []string{}
	}
	p.reply <- answers
	return nil
}

// CancelLoginPrompt gives up on the question id; the login ends without
// sending anything.
func (m *Manager) CancelLoginPrompt(id string) {
	m.promptMu.Lock()
	p, ok := m.prompts[id]
	delete(m.prompts, id)
	m.promptMu.Unlock()
	if ok {
		close(p.reply)
	}
}

// cancelPromptsOf gives up on every question a server's login waits on.
func (m *Manager) cancelPromptsOf(server string) {
	m.promptMu.Lock()
	defer m.promptMu.Unlock()
	for id, p := range m.prompts {
		if p.server == server {
			delete(m.prompts, id)
			close(p.reply)
		}
	}
}

// codeWords mark a question that asks for a one-time code, not the
// password. "Passcode" is Duo's word for one.
var codeWords = []string{"code", "token", "otp", "one-time", "one time", "verification", "pin", "duo", "option"}

// isPasswordQuestion reports whether a saved password may answer q: a
// hidden question that does not ask for a code. PAM words the password
// question in the server's language ("Passwort:", "Mot de passe :"), so
// the test is what it is not, as every hidden question got the password
// before ADR 0059.
func isPasswordQuestion(q string, echo bool) bool {
	if echo {
		return false
	}
	q = strings.ToLower(q)
	for _, w := range codeWords {
		if strings.Contains(q, w) {
			return false
		}
	}
	return true
}

// answerRound answers a keyboard-interactive round with questions: a saved
// password answers the password questions, the person the rest. With no
// one to ask, nothing is sent (errUnanswered).
func (w *signWatch) answerRound(name, instruction string, questions []string, echos []bool, pw string) ([]string, error) {
	answers := make([]string, len(questions))
	var ask []int
	for i, q := range questions {
		echo := i < len(echos) && echos[i]
		if pw != "" && isPasswordQuestion(q, echo) {
			answers[i] = pw
		} else {
			ask = append(ask, i)
		}
	}
	if len(ask) == 0 {
		return answers, nil
	}
	if w == nil || w.ask == nil {
		return nil, errUnanswered
	}
	w.interacted.Store(true)
	qs := make([]string, len(ask))
	es := make([]bool, len(ask))
	for j, i := range ask {
		qs[j] = questions[i]
		es[j] = i < len(echos) && echos[i]
	}
	got, err := w.ask(name, instruction, qs, es)
	if err != nil {
		return nil, err
	}
	if len(got) != len(ask) {
		return nil, errUnanswered
	}
	for j, i := range ask {
		answers[i] = got[j]
	}
	return answers, nil
}

func promptID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// clip cleans server text as a banner is cleaned (no control characters,
// valid UTF-8) and cuts it to n bytes on a rune boundary.
func clip(s string, n int) string {
	s = cleanBanner(s)
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return strings.TrimSpace(s)
}
