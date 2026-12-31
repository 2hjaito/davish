package app

import (
	"crypto/rand"
	"encoding/base64"
	"strings"

	qrcode "github.com/skip2/go-qrcode"

	"davish/internal/access"
	"davish/internal/apperr"
	"davish/internal/sshkeys"
	"davish/internal/store"
	"davish/internal/users"
)

// UsersInvite makes an invitation to log in to user on serverID (ADR 0057 §3).
func (a *App) UsersInvite(serverID, user, ownerName string) (access.AccountInvited, error) {
	if err := a.lock.Check(); err != nil {
		return access.AccountInvited{}, err
	}
	return a.access.InviteAccount(a.ctx, serverID, user, ownerName)
}

// UsersPendingRequests lists the account requests that came by mailbox.
func (a *App) UsersPendingRequests() []string {
	if a.lock.Check() != nil {
		return []string{}
	}
	return a.access.PendingAccounts()
}

// UsersOpenRequest reads a request for the approval screen.
func (a *App) UsersOpenRequest(text string) (access.AccountAskView, error) {
	if err := a.lock.Check(); err != nil {
		return access.AccountAskView{}, err
	}
	return a.access.OpenAccountAsk(a.ctx, text)
}

// UsersPlanApprove gives the command that adds the request's key.
func (a *App) UsersPlanApprove(text string) (users.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return users.Plan{}, err
	}
	v, err := a.access.OpenAccountAsk(a.ctx, text)
	if err != nil {
		return users.Plan{}, err
	}
	return a.users.PlanAddKey(a.ctx, v.Ask.Server, v.Ask.User, v.Ask.Key)
}

// UsersApprove adds the request's key with the confirmed command and
// answers the person.
func (a *App) UsersApprove(text, command string) (access.Approved, error) {
	if err := a.lock.Check(); err != nil {
		return access.Approved{}, err
	}
	ctx := a.change()
	return a.access.ApproveAccount(ctx, text, func(ask access.AccountAsk) error {
		_, err := a.users.AddKey(ctx, ask.Server, ask.User, ask.Key, command)
		return err
	})
}

// UsersPreviewInvite reads an invitation this device was sent.
func (a *App) UsersPreviewInvite(text string) (access.AccountInviteView, error) {
	if err := a.lock.Check(); err != nil {
		return access.AccountInviteView{}, err
	}
	return a.access.PreviewAccountInvite(text)
}

// UsersJoined is a server added from an invitation, and the request sent.
type UsersJoined struct {
	Server store.Server     `json:"server"`
	Asked  access.Asked     `json:"asked"`
	Key    sshkeys.LocalKey `json:"key"`
}

// UsersAcceptInvite makes this device's key for the invitation, adds the
// server and sends the request with the public key.
func (a *App) UsersAcceptInvite(text, name string) (UsersJoined, error) {
	if err := a.lock.Check(); err != nil {
		return UsersJoined{}, err
	}
	v, err := a.access.PreviewAccountInvite(text)
	if err != nil {
		return UsersJoined{}, err
	}
	dir, err := sshkeys.LocalDir()
	if err != nil {
		return UsersJoined{}, err
	}
	var tag [3]byte
	if _, err := rand.Read(tag[:]); err != nil {
		return UsersJoined{}, apperr.Wrap(apperr.Internal, "no randomness", err)
	}
	k, err := sshkeys.GenerateLocal(dir, users.JoinKeyName(v.Invite.User, tag), name, "")
	if err != nil {
		return UsersJoined{}, err
	}
	srv, asked, err := a.access.AcceptAccountInvite(a.ctx, text, k.Public, k.Path, name)
	if err != nil {
		return UsersJoined{}, err
	}
	return UsersJoined{Server: srv, Asked: asked, Key: k}, nil
}

// UsersAnswer takes an owner's reply pasted for localID.
func (a *App) UsersAnswer(localID, text string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.AnswerAccount(localID, text)
}

// UsersJoins tells, for each server joined by invitation, whether its owner approved.
func (a *App) UsersJoins() map[string]bool {
	if a.lock.Check() != nil {
		return map[string]bool{}
	}
	return a.access.AccountJoins()
}

// UsersQR draws an account invitation link (davish://account/#…) as a QR
// code a phone's camera opens in Davish, as a data: URL.
func (a *App) UsersQR(link string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	if !strings.HasPrefix(link, access.AccountLinkPrefix+"DAVISH-ACCESS1:account-invite.") || len(link) > 8<<10 {
		return "", apperr.New(apperr.InvalidInput, "not an account invitation link")
	}
	png, err := qrcode.Encode(link, qrcode.Low, 720)
	if err != nil {
		return "", apperr.Wrap(apperr.HandoffTooLarge, "cannot draw the code", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}
