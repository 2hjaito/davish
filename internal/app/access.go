package app

import (
	"encoding/base64"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"davish/internal/access"
	"davish/internal/apperr"
	"davish/internal/store"
)

// Davish Access (ADR 0051): thin bindings over access.Service.

// AccessView reads a server's Davish Access state and setup plan.
func (a *App) AccessView(serverID string) (access.ServerView, error) {
	if err := a.lock.Check(); err != nil {
		return access.ServerView{}, err
	}
	return a.access.View(a.ctx, serverID)
}

// AccessSetup runs the confirmed setup command.
func (a *App) AccessSetup(serverID, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.Setup(a.change(), serverID, command)
}

// AccessRemoveSetup runs the confirmed removal of the setup.
func (a *App) AccessRemoveSetup(serverID, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.RemoveSetup(a.change(), serverID, command)
}

// AccessScan lists what an access user could read anyway.
func (a *App) AccessScan(serverID string) (access.Scan, error) {
	if err := a.lock.Check(); err != nil {
		return access.Scan{}, err
	}
	return a.access.Scan(a.ctx, serverID)
}

// AccessPlanUser gives the commands for an access user.
func (a *App) AccessPlanUser(serverID string, spec access.UserSpec) (access.UserPlan, error) {
	if err := a.lock.Check(); err != nil {
		return access.UserPlan{}, err
	}
	return a.access.PlanUser(a.ctx, serverID, spec)
}

// AccessCreateUser runs the confirmed create command.
func (a *App) AccessCreateUser(serverID string, spec access.UserSpec, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.CreateUser(a.change(), serverID, spec, command)
}

// AccessListRemoval tells what removing an access user takes away.
func (a *App) AccessListRemoval(serverID, name string) (access.Removal, error) {
	if err := a.lock.Check(); err != nil {
		return access.Removal{}, err
	}
	return a.access.ListRemoval(a.ctx, serverID, name)
}

// AccessRemoveUser runs the confirmed removal; it returns a kept home folder.
func (a *App) AccessRemoveUser(serverID, name, command string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.access.RemoveUser(a.change(), serverID, name, command)
}

// AccessInvite makes the invitation for an access user.
func (a *App) AccessInvite(serverID, user, ownerName string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.access.Invite(a.ctx, serverID, user, ownerName)
}

// AccessOpenRequest reads a request for the approval screen.
func (a *App) AccessOpenRequest(text string) (access.AskView, error) {
	if err := a.lock.Check(); err != nil {
		return access.AskView{}, err
	}
	return a.access.OpenRequest(a.ctx, text)
}

// AccessPin remembers a member after the safety number was compared.
func (a *App) AccessPin(identity, name string) (access.Member, error) {
	if err := a.lock.Check(); err != nil {
		return access.Member{}, err
	}
	return a.access.Pin(identity, name)
}

// AccessUnpin forgets a member.
func (a *App) AccessUnpin(fingerprint string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.Unpin(fingerprint)
}

// AccessMembers lists the pinned members.
func (a *App) AccessMembers() ([]access.Member, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.Members(), nil
}

// AccessApprove signs a request and returns the reply for the member.
func (a *App) AccessApprove(text string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.access.Approve(a.ctx, text)
}

// AccessLog returns the issuance log, newest first.
func (a *App) AccessLog() ([]access.Issued, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.Log(), nil
}

// AccessPlanRevoke gives the revoke command. Serials are decimal strings:
// 64-bit numbers do not survive JavaScript's.
func (a *App) AccessPlanRevoke(serverID, user string, serials []string) (access.Plan, error) {
	if err := a.lock.Check(); err != nil {
		return access.Plan{}, err
	}
	n, err := access.ParseSerials(serials)
	if err != nil {
		return access.Plan{}, err
	}
	return a.access.PlanRevoke(a.ctx, serverID, user, n)
}

// AccessRevoke runs the confirmed revoke.
func (a *App) AccessRevoke(serverID, user string, serials []string, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	n, err := access.ParseSerials(serials)
	if err != nil {
		return err
	}
	return a.access.Revoke(a.change(), serverID, user, n, command)
}

// AccessLogins reads the server's certificate logins of the last week.
func (a *App) AccessLogins(serverID string) ([]access.Login, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.Logins(a.ctx, serverID)
}

// AccessPreviewInvite reads an invitation without saving it.
func (a *App) AccessPreviewInvite(text string) (access.InviteView, error) {
	if err := a.lock.Check(); err != nil {
		return access.InviteView{}, err
	}
	return a.access.PreviewInvite(text)
}

// AccessAcceptInvite saves the invitation's server on this device.
func (a *App) AccessAcceptInvite(text string) (store.Server, error) {
	if err := a.lock.Check(); err != nil {
		return store.Server{}, err
	}
	return a.access.AcceptInvite(a.ctx, text)
}

// AccessAsk makes this device's request; minutes is the duration asked.
func (a *App) AccessAsk(serverID string, minutes int, reason, name string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	return a.access.Ask(serverID, time.Duration(minutes)*time.Minute, reason, name)
}

// AccessAnswer takes the owner's reply and stores its certificate.
func (a *App) AccessAnswer(serverID, text string) (access.Grant, error) {
	if err := a.lock.Check(); err != nil {
		return access.Grant{}, err
	}
	return a.access.Answer(serverID, text)
}

// AccessGrant reads the certificate this device holds for a server.
func (a *App) AccessGrant(serverID string) (access.Grant, error) {
	if err := a.lock.Check(); err != nil {
		return access.Grant{}, err
	}
	return a.access.Grant(serverID)
}

// AccessQR draws an invitation, request or reply as a QR code (a PNG data
// URL). They hold no secret (internal/access).
func (a *App) AccessQR(text string) (string, error) {
	if err := a.lock.Check(); err != nil {
		return "", err
	}
	if !strings.HasPrefix(text, "DAVISH-ACCESS1:") || len(text) > 8<<10 {
		return "", apperr.New(apperr.InvalidInput, "not a Davish Access text")
	}
	png, err := qrcode.Encode(text, qrcode.Low, 720)
	if err != nil {
		return "", apperr.Wrap(apperr.HandoffTooLarge, "cannot draw the code", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}
