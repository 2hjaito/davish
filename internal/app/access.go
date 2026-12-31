package app

import (
	"context"
	"encoding/base64"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"davish/internal/access"
	"davish/internal/apperr"
	"davish/internal/conn"
	"davish/internal/store"
	davsync "davish/internal/sync"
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

// AccessPin remembers a member after the safety number was compared, with
// the account and box key its request carried ("" for none).
func (a *App) AccessPin(identity, name, account, box string) (access.Member, error) {
	if err := a.lock.Check(); err != nil {
		return access.Member{}, err
	}
	return a.access.Pin(identity, name, account, box)
}

// AccessShare sends the chosen members a list of the chosen servers and
// commands; it returns the fingerprints it went to.
func (a *App) AccessShare(members, serverIDs []string, commands []access.SharedCommand, ownerName string) ([]string, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	servers, err := a.access.SharedServers(a.ctx, serverIDs)
	if err != nil {
		return nil, err
	}
	return a.access.Share(a.ctx, members, access.SharedList{OwnerName: ownerName, Servers: servers, Commands: commands})
}

// AccessShared lists what owners shared with this device.
func (a *App) AccessShared() ([]access.Shared, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.SharedWithMe(), nil
}

// AccessAddShared saves one shared server on this device.
func (a *App) AccessAddShared(owner string, index int) (store.Server, error) {
	if err := a.lock.Check(); err != nil {
		return store.Server{}, err
	}
	return a.access.AddShared(a.ctx, owner, index)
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

// AccessApprove signs a request and returns the reply for the member, sent
// through the account mailbox when the request came with one.
func (a *App) AccessApprove(text string) (access.Approved, error) {
	if err := a.lock.Check(); err != nil {
		return access.Approved{}, err
	}
	return a.access.Approve(a.ctx, text)
}

// AccessPending lists the requests that came through the mailbox.
func (a *App) AccessPending() ([]string, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.Pending(), nil
}

// AccessCheckInbox looks at the mailbox now.
func (a *App) AccessCheckInbox() (access.Inbox, error) {
	if err := a.lock.Check(); err != nil {
		return access.Inbox{}, err
	}
	return a.access.CheckInbox(a.ctx)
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

// AccessAsk makes this device's request; minutes is the duration asked. It
// goes through the account mailbox when both sides have an account.
func (a *App) AccessAsk(serverID string, minutes int, reason, name string) (access.Asked, error) {
	if err := a.lock.Check(); err != nil {
		return access.Asked{}, err
	}
	return a.access.Ask(a.ctx, serverID, time.Duration(minutes)*time.Minute, reason, name)
}

// accessInboxEvery is how often a running Davish looks at the mailbox.
const accessInboxEvery = time.Minute

// watchAccess looks at the Davish Access mailbox while the app runs and
// tells the frontend what arrived ("access:inbox"). It never runs while
// the app is locked, and does nothing without an account.
func (a *App) watchAccess(ctx context.Context) {
	ready := func() bool { return a.lock.Check() == nil }
	// The emitter takes no context: it reaches the frontend through Wails.
	found := func(in access.Inbox) { emitter{a}.Emit("access:inbox", in) } //nolint:contextcheck // see above
	go a.access.WatchInbox(ctx, accessInboxEvery, ready, found)
	// Certificate logins on the servers Davish is connected to (ADR 0054).
	seen := func(l access.LoginSeen) { emitter{a}.Emit("access:login", l) } //nolint:contextcheck // see above
	go a.access.WatchLogins(ctx, accessLoginsEvery, a.connectedServers, ready, seen)
}

// accessLoginsEvery is how often the sshd logs are read for new logins.
const accessLoginsEvery = time.Minute

// connectedServers lists the saved servers Davish is connected to now.
func (a *App) connectedServers() []string {
	list, err := a.store.Servers(a.ctx)
	if err != nil {
		return nil
	}
	var ids []string
	for _, srv := range list {
		if a.conns.State(srv.ID) == conn.StateConnected {
			ids = append(ids, srv.ID)
		}
	}
	return ids
}

// accessMailbox gives access.Service the account mailbox.
type accessMailbox struct{ m *davsync.Mailbox }

func (x accessMailbox) Me(ctx context.Context) (string, error) { return x.m.Me(ctx) }
func (x accessMailbox) Send(ctx context.Context, to string, body []byte) error {
	return x.m.Send(ctx, to, body)
}
func (x accessMailbox) Delete(ctx context.Context, id string) error { return x.m.Delete(ctx, id) }
func (x accessMailbox) List(ctx context.Context) ([]access.MailMessage, error) {
	msgs, err := x.m.List(ctx)
	out := make([]access.MailMessage, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, access.MailMessage{ID: m.ID, Sender: m.Sender, Body: m.Body})
	}
	return out, err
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

// AccessGroups lists the access group templates on this device.
func (a *App) AccessGroups() ([]access.GroupTemplate, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.Groups(), nil
}

// AccessSaveGroup makes or updates an access group template.
func (a *App) AccessSaveGroup(name string, journal bool) (access.GroupTemplate, error) {
	if err := a.lock.Check(); err != nil {
		return access.GroupTemplate{}, err
	}
	return a.access.SaveGroup(name, journal)
}

// AccessDeleteGroup forgets a template no server has.
func (a *App) AccessDeleteGroup(name string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.DeleteGroup(name)
}

// AccessPlanGroup gives the commands for an access group on a server.
func (a *App) AccessPlanGroup(serverID string, spec access.GroupSpec) (access.GroupPlan, error) {
	if err := a.lock.Check(); err != nil {
		return access.GroupPlan{}, err
	}
	return a.access.PlanGroup(a.ctx, serverID, spec)
}

// AccessSetUpGroup runs the confirmed command that makes an access group.
func (a *App) AccessSetUpGroup(serverID string, spec access.GroupSpec, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.SetUpGroup(a.change(), serverID, spec, command)
}

// AccessPlanGroupChange gives the command that changes a group's folders.
func (a *App) AccessPlanGroupChange(serverID string, spec access.GroupSpec) (access.GroupChange, error) {
	if err := a.lock.Check(); err != nil {
		return access.GroupChange{}, err
	}
	return a.access.PlanGroupChange(a.ctx, serverID, spec)
}

// AccessChangeGroup runs the confirmed change of a group's folders.
func (a *App) AccessChangeGroup(serverID string, spec access.GroupSpec, old []string, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.ChangeGroup(a.change(), serverID, spec, old, command)
}

// AccessListGroupRemoval tells what removing an access group takes away.
func (a *App) AccessListGroupRemoval(serverID, name string) (access.GroupRemoval, error) {
	if err := a.lock.Check(); err != nil {
		return access.GroupRemoval{}, err
	}
	return a.access.ListGroupRemoval(a.ctx, serverID, name)
}

// AccessRemoveGroup runs the confirmed removal of an access group.
func (a *App) AccessRemoveGroup(serverID, name, command string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.RemoveGroup(a.change(), serverID, name, command)
}

// AccessInviteToGroup invites a person into an access group for days.
func (a *App) AccessInviteToGroup(group, person, ownerName string, days int) (access.GroupInvited, error) {
	if err := a.lock.Check(); err != nil {
		return access.GroupInvited{}, err
	}
	return a.access.InviteToGroup(a.ctx, group, person, ownerName, days)
}

// AccessPendingJoins lists the join requests waiting for this owner.
func (a *App) AccessPendingJoins() ([]string, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.PendingJoins(), nil
}

// AccessOpenJoin reads a join request for the owner.
func (a *App) AccessOpenJoin(text string) (access.JoinView, error) {
	if err := a.lock.Check(); err != nil {
		return access.JoinView{}, err
	}
	return a.access.OpenJoin(text)
}

// AccessMatchJoin records that the owner compared the safety number.
func (a *App) AccessMatchJoin(text string) (access.Member, error) {
	if err := a.lock.Check(); err != nil {
		return access.Member{}, err
	}
	return a.access.MatchJoin(text)
}

// AccessApproveJoin puts the person into the group.
func (a *App) AccessApproveJoin(text string) (access.Member, error) {
	if err := a.lock.Check(); err != nil {
		return access.Member{}, err
	}
	return a.access.ApproveJoin(text)
}

// AccessSendInvite makes a server invitation for a group member and sends it
// through the mailbox when it can.
func (a *App) AccessSendInvite(serverID, user, fingerprint, ownerName string) (access.Asked, error) {
	if err := a.lock.Check(); err != nil {
		return access.Asked{}, err
	}
	return a.access.SendInvite(a.ctx, serverID, user, fingerprint, ownerName)
}

// AccessPreviewGroupInvite reads a group invitation or its link.
func (a *App) AccessPreviewGroupInvite(text string) (access.GroupInviteView, error) {
	if err := a.lock.Check(); err != nil {
		return access.GroupInviteView{}, err
	}
	return a.access.PreviewGroupInvite(text)
}

// AccessJoinGroup answers a group invitation.
func (a *App) AccessJoinGroup(text, name string) (access.Asked, error) {
	if err := a.lock.Check(); err != nil {
		return access.Asked{}, err
	}
	return a.access.JoinGroup(a.ctx, text, name)
}

// AccessOffers lists the server invitations waiting for this member.
func (a *App) AccessOffers() ([]string, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.Offers(), nil
}

// AccessDropOffer forgets a waiting server invitation.
func (a *App) AccessDropOffer(text string) error {
	if err := a.lock.Check(); err != nil {
		return err
	}
	return a.access.DropOffer(text)
}

// AccessPendingViews reads the waiting requests for the owner's list.
func (a *App) AccessPendingViews() ([]access.PendingView, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.PendingViews(a.ctx), nil
}

// AccessApproveMany signs several requests with one fingerprint check.
func (a *App) AccessApproveMany(texts []string) ([]access.ApproveResult, error) {
	if err := a.lock.Check(); err != nil {
		return nil, err
	}
	return a.access.ApproveMany(a.ctx, texts)
}
