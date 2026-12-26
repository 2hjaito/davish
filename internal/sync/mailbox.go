package sync

import (
	"context"
	"encoding/base64"
	"errors"
)

// Mailbox passes sealed Davish Access messages through the account
// (ADR 0051): this device's account id, and send, list and delete with a
// fresh access token each time.
type Mailbox struct {
	auth *Auth
}

// NewMailbox gives the account's mailbox.
func NewMailbox(a *Auth) *Mailbox { return &Mailbox{auth: a} }

// Me is this device's account id; ErrNotSignedIn without an account.
func (m *Mailbox) Me(ctx context.Context) (string, error) {
	_, _, id, err := m.auth.session(ctx)
	if err == nil && id == "" {
		err = ErrNotSignedIn
	}
	return id, err
}

// Send posts body to the account to.
func (m *Mailbox) Send(ctx context.Context, to string, body []byte) error {
	c, tok, _, err := m.auth.session(ctx)
	if err != nil {
		return err
	}
	return c.SendAccess(ctx, tok, to, body)
}

// Message is a waiting message, body decoded.
type Message struct {
	ID     string
	Sender string
	Body   []byte
}

// List returns the waiting messages; a body that does not decode is skipped.
func (m *Mailbox) List(ctx context.Context) ([]Message, error) {
	c, tok, _, err := m.auth.session(ctx)
	if err != nil {
		return nil, err
	}
	msgs, err := c.AccessMessages(ctx, tok)
	if err != nil {
		return nil, err
	}
	out := make([]Message, 0, len(msgs))
	for _, x := range msgs {
		b, err := base64.RawURLEncoding.DecodeString(x.Body)
		if err != nil {
			continue
		}
		out = append(out, Message{ID: x.ID, Sender: x.Sender, Body: b})
	}
	return out, nil
}

// Delete removes a message.
func (m *Mailbox) Delete(ctx context.Context, id string) error {
	c, tok, _, err := m.auth.session(ctx)
	if err != nil {
		return err
	}
	return c.DeleteAccess(ctx, tok, id)
}

// NotSignedIn tells whether err means there is no account here.
func NotSignedIn(err error) bool { return errors.Is(err, ErrNotSignedIn) }
