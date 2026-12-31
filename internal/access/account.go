package access

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
)

// Invitations to a real account with a fixed key (ADR 0057 §3). The owner
// invites; the invited person's Davish makes its own key and sends the
// public half back; the owner compares the safety number and approves; the
// key goes into the account's authorized_keys (internal/users). Nothing
// secret travels: the invitation names a server and an account, the request
// a public key, the reply only says yes.

// AccountLinkPrefix starts the link that opens an account invitation in
// Davish; the app registers davish:// on desktops and phones.
const AccountLinkPrefix = "davish://account/#"

// AccountTTL is how long an account invitation, and the request made from
// it, may wait: a person may answer days later.
const AccountTTL = 7 * 24 * time.Hour

// AccountInvite is an invitation to log in to an existing account.
type AccountInvite struct {
	ID        string `json:"id"`
	Server    string `json:"server"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	HostKey   string `json:"hostKey"`
	Owner     string `json:"owner"`
	OwnerName string `json:"ownerName"`
	Expires   int64  `json:"expires"`
	Account   string `json:"account,omitempty"`
	Box       string `json:"box,omitempty"`
}

// AccountAsk is the invited person's answer: the key to put in the account.
type AccountAsk struct {
	ID      string `json:"id"`
	Invite  string `json:"invite"`
	Server  string `json:"server"`
	User    string `json:"user"`
	Key     string `json:"key"`
	Member  string `json:"member"`
	Name    string `json:"name"`
	Expires int64  `json:"expires"`
	Account string `json:"account,omitempty"`
	Box     string `json:"box,omitempty"`
	// Identity is Member's fingerprint, filled in when opened.
	Identity string `json:"-"`
}

// AccountReply tells the person the key was added.
type AccountReply struct {
	Request string `json:"request"`
	Invite  string `json:"invite"`
}

// accountUser is a Linux account name the Users app may invite to.
func accountUser(u string) bool {
	if len(u) == 0 || len(u) > 32 || strings.HasPrefix(u, "davish-") {
		return false
	}
	for i, r := range u {
		ok := r == '_' || (r >= 'a' && r <= 'z') || (i > 0 && (r == '-' || (r >= '0' && r <= '9')))
		if !ok {
			return false
		}
	}
	return true
}

func (inv AccountInvite) check() error {
	if len(inv.ID) != 32 || !serverID.MatchString(inv.Server) || !accountUser(inv.User) {
		return apperr.New(apperr.InvalidInput, "the invitation's account is not valid")
	}
	if !store.ValidHost(inv.Host) || inv.Port < 1 || inv.Port > 65535 || !cleanText(inv.Name, maxName) || !cleanText(inv.OwnerName, maxName) {
		return apperr.New(apperr.InvalidInput, "the invitation's server details are not valid")
	}
	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(inv.HostKey)); err != nil {
		return apperr.New(apperr.InvalidInput, "the invitation has no valid host key")
	}
	if !mailboxFields(inv.Account, inv.Box) {
		return apperr.New(apperr.InvalidInput, "the invitation's account details are not valid")
	}
	return nil
}

func newID(rnd io.Reader) (string, error) {
	var b [16]byte
	if _, err := io.ReadFull(rnd, b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// MakeAccountInvite seals an invitation signed by id.
func MakeAccountInvite(id *Identity, inv AccountInvite, now time.Time) (string, error) {
	inv.Owner = id.Public()
	inv.Expires = now.Add(AccountTTL).Unix()
	if err := inv.check(); err != nil {
		return "", err
	}
	return seal(id, "account-invite", inv)
}

// OpenAccountInvite checks an invitation's signature and expiry.
func OpenAccountInvite(text string, now time.Time) (AccountInvite, error) {
	body, sig, err := open(text, "account-invite")
	if err != nil {
		return AccountInvite{}, err
	}
	var inv AccountInvite
	if err := json.Unmarshal(body, &inv); err != nil {
		return AccountInvite{}, apperr.New(apperr.InvalidInput, "this invitation is damaged")
	}
	if err := verify(inv.Owner, "account-invite", body, sig); err != nil {
		return AccountInvite{}, err
	}
	if err := inv.check(); err != nil {
		return AccountInvite{}, err
	}
	if now.Unix() > inv.Expires {
		return AccountInvite{}, apperr.New(apperr.InvalidInput, "this invitation has expired; ask for a new one")
	}
	return inv, nil
}

// cleanKey takes one public key line and gives it back plain: no options.
func cleanKey(line string) (string, error) {
	pk, _, opts, rest, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(line)))
	if err != nil || len(opts) > 0 || len(rest) > 0 {
		return "", apperr.New(apperr.InvalidInput, "not a plain public key")
	}
	if _, ok := pk.(*ssh.Certificate); ok {
		return "", apperr.New(apperr.InvalidInput, "not a plain public key")
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk))), nil
}

// MakeAccountRequest seals this device's answer to inv with its public key.
func MakeAccountRequest(id *Identity, inv AccountInvite, key, name, account string, now time.Time, rnd io.Reader) (string, AccountAsk, error) {
	k, err := cleanKey(key)
	if err != nil {
		return "", AccountAsk{}, err
	}
	rid, err := newID(rnd)
	if err != nil {
		return "", AccountAsk{}, err
	}
	r := AccountAsk{
		ID: rid, Invite: inv.ID, Server: inv.Server, User: inv.User, Key: k, Member: id.Public(),
		Name: strings.TrimSpace(name), Expires: now.Add(AccountTTL).Unix(),
	}
	if account != "" {
		r.Account, r.Box = account, id.BoxPublic()
	}
	if !cleanText(r.Name, maxName) {
		return "", AccountAsk{}, apperr.New(apperr.InvalidInput, "the name is too long")
	}
	text, err := seal(id, "account-request", r)
	return text, r, err
}

// OpenAccountRequest checks a request's signature (by the identity it
// carries), its expiry and its fields. Whether it answers an invitation of
// this owner is the Book's call.
func OpenAccountRequest(text string, now time.Time) (AccountAsk, error) {
	body, sig, err := open(text, "account-request")
	if err != nil {
		return AccountAsk{}, err
	}
	var r AccountAsk
	if err := json.Unmarshal(body, &r); err != nil {
		return AccountAsk{}, apperr.New(apperr.InvalidInput, "this request is damaged")
	}
	if err := verify(r.Member, "account-request", body, sig); err != nil {
		return AccountAsk{}, err
	}
	if now.Unix() > r.Expires || r.Expires > now.Add(AccountTTL+time.Minute).Unix() {
		return AccountAsk{}, apperr.New(apperr.InvalidInput, "this request has expired; send a new invitation")
	}
	k, err := cleanKey(r.Key)
	if err != nil || k != r.Key || !accountUser(r.User) || !serverID.MatchString(r.Server) || !cleanText(r.Name, maxName) || !mailboxFields(r.Account, r.Box) {
		return AccountAsk{}, apperr.New(apperr.InvalidInput, "this request is damaged")
	}
	r.Identity = identityFingerprint(r.Member)
	return r, nil
}

// MakeAccountReply seals the owner's yes.
func MakeAccountReply(id *Identity, r AccountAsk) (string, error) {
	return seal(id, "account-reply", AccountReply{Request: r.ID, Invite: r.Invite})
}

// OpenAccountReply checks a reply against the invitation it answers.
func OpenAccountReply(text string, inv AccountInvite) (AccountReply, error) {
	body, sig, err := open(text, "account-reply")
	if err != nil {
		return AccountReply{}, err
	}
	if err := verify(inv.Owner, "account-reply", body, sig); err != nil {
		return AccountReply{}, err
	}
	var rep AccountReply
	if err := json.Unmarshal(body, &rep); err != nil || rep.Invite != inv.ID {
		return AccountReply{}, apperr.New(apperr.InvalidInput, "this reply does not answer that invitation")
	}
	return rep, nil
}

// ---------- the owner's side ----------

// AccountInvited is an invitation as the owner hands it on.
type AccountInvited struct {
	Text string `json:"text"`
	// Link opens it in Davish: davish://account/#…, the text as it is
	// (base64url, dots and a colon need no escaping in a fragment).
	Link string `json:"link"`
}

// InviteAccount makes an invitation to user on serverID. The account must
// exist; the caller (the Users app) offers only accounts it listed.
func (s *Service) InviteAccount(ctx context.Context, serverID, user, ownerName string) (AccountInvited, error) {
	if !accountUser(user) {
		return AccountInvited{}, apperr.New(apperr.InvalidInput, "not an account Davish invites to")
	}
	srv, err := s.servers.Server(ctx, serverID)
	if err != nil {
		return AccountInvited{}, err
	}
	if srv.JumpID != "" || srv.ProxyCommand != "" {
		return AccountInvited{}, apperr.New(apperr.InvalidInput, "this server is reached through a jump server or a proxy; the person could not reach it directly")
	}
	lines, err := s.hostKeys.KnownLines(net.JoinHostPort(srv.Host, strconv.Itoa(srv.Port)))
	if err != nil || len(lines) == 0 {
		return AccountInvited{}, apperr.New(apperr.InvalidInput, "Davish has no pinned host key for this server yet; connect to it first")
	}
	_, _, hk, _, _, err := ssh.ParseKnownHosts([]byte(lines[0]))
	if err != nil {
		return AccountInvited{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return AccountInvited{}, err
	}
	iid, err := newID(s.rnd)
	if err != nil {
		return AccountInvited{}, err
	}
	inv := AccountInvite{
		ID: iid, Server: serverID, Name: srv.Name, Host: srv.Host, Port: srv.Port, User: user,
		HostKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hk))), OwnerName: strings.TrimSpace(ownerName),
	}
	if me := s.me(ctx); me != "" {
		inv.Account, inv.Box = me, id.BoxPublic()
	}
	text, err := MakeAccountInvite(id, inv, s.now())
	if err != nil {
		return AccountInvited{}, err
	}
	if err := s.book.SaveAccountInvite(SentAccountInvite{ID: iid, Server: serverID, User: user, Expires: s.now().Add(AccountTTL).Unix()}); err != nil {
		return AccountInvited{}, err
	}
	return AccountInvited{Text: text, Link: AccountLinkPrefix + text}, nil
}

// AccountAskView is a request as the owner's approval shows it.
type AccountAskView struct {
	Ask        AccountAsk `json:"ask"`
	Safety     string     `json:"safety"`
	ServerName string     `json:"serverName"`
	// Fingerprint is the SHA256 fingerprint of the key to add.
	Fingerprint string `json:"fingerprint"`
}

// OpenAccountAsk reads a request for the approval screen: signed, not
// expired, and answering an unused invitation of this device for that
// server and account.
func (s *Service) OpenAccountAsk(ctx context.Context, text string) (AccountAskView, error) {
	ask, err := s.checkAccountAsk(text)
	if err != nil {
		return AccountAskView{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return AccountAskView{}, err
	}
	v := AccountAskView{Ask: ask, Safety: SafetyNumber(id.Public(), ask.Member)}
	if srv, err := s.servers.Server(ctx, ask.Server); err == nil {
		v.ServerName = srv.Name
	}
	if k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(ask.Key)); err == nil {
		v.Fingerprint = ssh.FingerprintSHA256(k)
	}
	return v, nil
}

func (s *Service) checkAccountAsk(text string) (AccountAsk, error) {
	ask, err := OpenAccountRequest(text, s.now())
	if err != nil {
		return AccountAsk{}, err
	}
	sent, ok := s.book.AccountInvite(ask.Invite)
	switch {
	case !ok:
		return AccountAsk{}, apperr.New(apperr.InvalidInput, "this request answers no invitation made on this device")
	case sent.Used:
		return AccountAsk{}, apperr.New(apperr.InvalidInput, "this invitation was already used; send a new one")
	case sent.Server != ask.Server || sent.User != ask.User:
		return AccountAsk{}, apperr.New(apperr.InvalidInput, "this request names another server or account than its invitation")
	case s.now().Unix() > sent.Expires:
		return AccountAsk{}, apperr.New(apperr.InvalidInput, "this invitation has expired; send a new one")
	}
	return ask, nil
}

// ApproveAccount runs install (which puts the key in the account, after the
// owner confirmed its command) for a checked request, marks its invitation
// used, and answers the person through the mailbox when it can.
func (s *Service) ApproveAccount(ctx context.Context, text string, install func(AccountAsk) error) (Approved, error) {
	ask, err := s.checkAccountAsk(text)
	if err != nil {
		return Approved{}, err
	}
	if err := s.authenticate(ctx, "add "+ask.Name+"'s key to "+ask.User); err != nil {
		return Approved{}, err
	}
	if err := install(ask); err != nil {
		return Approved{}, err
	}
	if err := s.book.UseAccountInvite(ask.Invite); err != nil {
		return Approved{}, err
	}
	s.mu.Lock()
	delete(s.accountPending, ask.ID)
	s.mu.Unlock()
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return Approved{}, err
	}
	reply, err := MakeAccountReply(id, ask)
	if err != nil {
		return Approved{}, err
	}
	out := Approved{Reply: reply}
	if s.mail != nil && ask.Account != "" && ask.Box != "" {
		if box, err := SealBox(ask.Box, []byte(reply), s.rnd); err == nil && s.mail.Send(ctx, ask.Account, box) == nil {
			out.Sent = true
		}
	}
	return out, nil
}

// PendingAccounts lists the account requests that came by mailbox and
// still answer an unused invitation.
func (s *Service) PendingAccounts() []string {
	s.mu.Lock()
	all := make(map[string]string, len(s.accountPending))
	for id, text := range s.accountPending {
		all[id] = text
	}
	s.mu.Unlock()
	out := []string{}
	for id, text := range all {
		if _, err := s.checkAccountAsk(text); err == nil {
			out = append(out, text)
			continue
		}
		s.mu.Lock()
		delete(s.accountPending, id)
		s.mu.Unlock()
	}
	slices.Sort(out)
	return out
}

// ---------- the invited person's side ----------

// AccountInviteView is an invitation as the person sees it before answering.
type AccountInviteView struct {
	Invite AccountInvite `json:"invite"`
	Safety string        `json:"safety"`
}

// PreviewAccountInvite reads an invitation, changing nothing.
func (s *Service) PreviewAccountInvite(text string) (AccountInviteView, error) {
	inv, err := OpenAccountInvite(strings.TrimPrefix(strings.TrimSpace(text), AccountLinkPrefix), s.now())
	if err != nil {
		return AccountInviteView{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return AccountInviteView{}, err
	}
	return AccountInviteView{Invite: inv, Safety: SafetyNumber(inv.Owner, id.Public())}, nil
}

// AcceptAccountInvite saves the invitation's server with keyPath (the key
// the app made for it, whose public half is key), pins its host key, and
// sends the request; the server is usable once the owner approves.
func (s *Service) AcceptAccountInvite(ctx context.Context, text, key, keyPath, name string) (store.Server, Asked, error) {
	inv, err := OpenAccountInvite(strings.TrimPrefix(strings.TrimSpace(text), AccountLinkPrefix), s.now())
	if err != nil {
		return store.Server{}, Asked{}, err
	}
	hk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(inv.HostKey))
	if err != nil {
		return store.Server{}, Asked{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return store.Server{}, Asked{}, err
	}
	me := ""
	if inv.Account != "" {
		me = s.me(ctx)
	}
	req, _, err := MakeAccountRequest(id, inv, key, name, me, s.now(), s.rnd)
	if err != nil {
		return store.Server{}, Asked{}, err
	}
	srv, err := s.servers.Save(ctx, store.Server{Name: inv.Name, Host: inv.Host, Port: inv.Port, User: inv.User, Auth: store.AuthKey, KeyPath: keyPath})
	if err != nil {
		return store.Server{}, Asked{}, err
	}
	if err := s.hostKeys.Add(net.JoinHostPort(inv.Host, strconv.Itoa(inv.Port)), hk); err != nil {
		return store.Server{}, Asked{}, err
	}
	if err := s.book.SaveAccountJoin(srv.ID, inv); err != nil {
		return store.Server{}, Asked{}, err
	}
	out := Asked{Request: req}
	if me != "" && inv.Box != "" && s.mail != nil {
		if box, err := SealBox(inv.Box, []byte(req), s.rnd); err == nil && s.mail.Send(ctx, inv.Account, box) == nil {
			out.Sent = true
		}
	}
	return srv, out, nil
}

// AnswerAccount takes the owner's reply for localID (pasted, when there was
// no mailbox) and marks the server approved.
func (s *Service) AnswerAccount(localID, text string) error {
	inv, ok := s.book.AccountJoin(localID)
	if !ok {
		return apperr.New(apperr.InvalidInput, "this server did not come from an account invitation")
	}
	if _, err := OpenAccountReply(text, inv); err != nil {
		return err
	}
	return s.book.ApproveAccountJoin(localID)
}

// AccountJoins lists the servers this device joined by invitation, by local
// id, and whether the owner approved.
func (s *Service) AccountJoins() map[string]bool { return s.book.AccountJoins() }
