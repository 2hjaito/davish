package access

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
	"davish/internal/sudo"
)

// Service is what the app's bindings call: it holds this device's keys, the
// Book, and the ways to reach servers, so each binding only passes its
// parameters along.

// RootRunner runs as root and tells how the login reaches root
// (sudo.Keeper).
type RootRunner interface {
	Runner
	State(ctx context.Context, serverID string) (string, error)
}

// Servers is the saved server list (store.Store).
type Servers interface {
	Server(ctx context.Context, id string) (store.Server, error)
	Save(ctx context.Context, srv store.Server) (store.Server, error)
}

// HostKeyStore is Davish's known_hosts (conn.HostKeys).
type HostKeyStore interface {
	KnownLines(addr string) ([]string, error)
	Add(addr string, key ssh.PublicKey) error
}

// Biometric is the OS fingerprint check (lock.Biometric).
type Biometric interface {
	Available() bool
	Authenticate(ctx context.Context, reason string) error
}

// Mailbox is the account mailbox (sync.Mailbox); nil without accounts.
type Mailbox interface {
	Me(ctx context.Context) (string, error)
	Send(ctx context.Context, to string, body []byte) error
	List(ctx context.Context) ([]MailMessage, error)
	Delete(ctx context.Context, id string) error
}

// MailMessage is a waiting sealed message.
type MailMessage struct {
	ID     string
	Sender string
	Body   []byte
}

// Service is safe for concurrent use; Book guards its own state.
type Service struct {
	root     RootRunner
	keys     KeyChecker
	kr       store.Keyring
	sec      SecretStore
	servers  Servers
	hostKeys HostKeyStore
	bio      Biometric
	book     *Book
	mail     Mailbox
	now      func() time.Time
	rnd      io.Reader

	mu sync.Mutex
	// pending are requests that came through the mailbox, by request id,
	// until approved or expired.
	pending map[string]string
}

// UseMailbox lets requests and replies go through the account (step 7).
func (s *Service) UseMailbox(m Mailbox) { s.mail = m }

// me is this device's account id, "" without one.
func (s *Service) me(ctx context.Context) string {
	if s.mail == nil {
		return ""
	}
	id, err := s.mail.Me(ctx)
	if err != nil {
		return ""
	}
	return id
}

// NewService wires the service; bookPath is the Book's file.
func NewService(root RootRunner, keys KeyChecker, kr store.Keyring, sec SecretStore, servers Servers, hostKeys HostKeyStore, bio Biometric, bookPath string) (*Service, error) {
	b, err := OpenBook(bookPath)
	if err != nil {
		return nil, err
	}
	return &Service{root: root, keys: keys, kr: kr, sec: sec, servers: servers, hostKeys: hostKeys, bio: bio, book: b, now: time.Now, rnd: rand.Reader, pending: map[string]string{}}, nil
}

// asRoot tells whether the login is root, so plans use no sudo.
func (s *Service) asRoot(ctx context.Context, serverID string) bool {
	st, err := s.root.State(ctx, serverID)
	return err == nil && st == sudo.Root
}

// ensureCA loads this device's CA, making it the first time it is needed.
func (s *Service) ensureCA() (*CA, error) {
	ca, err := LoadCA(s.kr)
	if errors.Is(err, ErrNoCA) {
		return CreateCA(s.kr, s.rnd)
	}
	return ca, err
}

// trusted is the server's CA lines with this device's added, as keys.
func trusted(st Status, ca *CA) []ssh.PublicKey {
	mine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey())))
	lines := slices.Clone(st.CAs)
	if !slices.Contains(lines, mine) {
		lines = append(lines, mine)
	}
	var keys []ssh.PublicKey
	for _, l := range lines {
		if k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(l)); err == nil {
			keys = append(keys, k)
		}
	}
	return keys
}

// ServerView is the owner's view of one server.
type ServerView struct {
	Status Status    `json:"status"`
	Plan   SetupPlan `json:"plan"`
	// Mine is set when this device's CA is among the server's.
	Mine bool `json:"mine"`
	// Root is set when the login is root (the plans use no sudo).
	Root bool `json:"root"`
}

// View reads a server's state and the plan for setting it up with this
// device's CA (made now if this device has none).
func (s *Service) View(ctx context.Context, serverID string) (ServerView, error) {
	st, err := ReadStatus(ctx, s.root, serverID, s.now())
	if err != nil {
		return ServerView{}, err
	}
	ca, err := s.ensureCA()
	if err != nil {
		return ServerView{}, err
	}
	root := s.asRoot(ctx, serverID)
	plan, err := PlanSetup(trusted(st, ca), st, root)
	if err != nil {
		return ServerView{}, err
	}
	mine := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey())))
	return ServerView{Status: st, Plan: plan, Mine: slices.Contains(st.CAs, mine), Root: root}, nil
}

// Setup runs the confirmed setup command.
func (s *Service) Setup(ctx context.Context, serverID, command string) error {
	st, err := ReadStatus(ctx, s.root, serverID, s.now())
	if err != nil {
		return err
	}
	ca, err := s.ensureCA()
	if err != nil {
		return err
	}
	return Setup(ctx, s.root, s.keys, serverID, trusted(st, ca), s.asRoot(ctx, serverID), command, s.now())
}

// RemoveSetup runs the confirmed removal of the setup.
func (s *Service) RemoveSetup(ctx context.Context, serverID, command string) error {
	return Remove(ctx, s.root, serverID, s.asRoot(ctx, serverID), command)
}

// Scan lists what an access user could read without being given it.
func (s *Service) Scan(ctx context.Context, serverID string) (Scan, error) {
	return ScanServer(ctx, s.root, serverID)
}

// PlanUser gives the commands for an access user on serverID.
func (s *Service) PlanUser(ctx context.Context, serverID string, u UserSpec) (UserPlan, error) {
	u.Server = serverID
	return PlanUser(u, s.asRoot(ctx, serverID))
}

// CreateUser runs the confirmed create command.
func (s *Service) CreateUser(ctx context.Context, serverID string, u UserSpec, command string) error {
	u.Server = serverID
	return CreateUser(ctx, s.root, serverID, u, s.asRoot(ctx, serverID), command)
}

// ListRemoval tells what removing an access user takes away.
func (s *Service) ListRemoval(ctx context.Context, serverID, name string) (Removal, error) {
	return ListRemoval(ctx, s.root, serverID, name)
}

// RemoveUser runs the confirmed removal; it returns a home folder it kept.
func (s *Service) RemoveUser(ctx context.Context, serverID, name, command string) (string, error) {
	return RemoveUser(ctx, s.root, serverID, name, s.asRoot(ctx, serverID), command)
}

// PlanGroup gives the commands for an access group on serverID.
func (s *Service) PlanGroup(ctx context.Context, serverID string, g GroupSpec) (GroupPlan, error) {
	return PlanGroup(g, s.asRoot(ctx, serverID))
}

// SetUpGroup runs the confirmed command that makes an access group, and
// records its folders in the template.
func (s *Service) SetUpGroup(ctx context.Context, serverID string, g GroupSpec, command string) error {
	if err := SetUpGroup(ctx, s.root, serverID, g, s.asRoot(ctx, serverID), command); err != nil {
		return err
	}
	return s.book.SetGroupServer(g.Name, serverID, slices.Clone(g.Folders))
}

// PlanGroupChange lists the group's folders and members on the server and
// gives the command that changes its folders to g's.
func (s *Service) PlanGroupChange(ctx context.Context, serverID string, g GroupSpec) (GroupChange, error) {
	r, err := ListGroupRemoval(ctx, s.root, serverID, g.Name)
	if err != nil {
		return GroupChange{}, err
	}
	if !r.Group {
		return GroupChange{}, apperr.New(apperr.InvalidInput, "there is no such access group on this server")
	}
	return PlanGroupChange(g, r.Folders, r.Members, s.asRoot(ctx, serverID))
}

// ChangeGroup runs the confirmed change, from the folders old listed.
func (s *Service) ChangeGroup(ctx context.Context, serverID string, g GroupSpec, old []string, command string) error {
	if err := ChangeGroup(ctx, s.root, serverID, g, old, s.asRoot(ctx, serverID), command); err != nil {
		return err
	}
	return s.book.SetGroupServer(g.Name, serverID, slices.Clone(g.Folders))
}

// Groups lists the group templates on this device.
func (s *Service) Groups() []GroupTemplate { return s.book.Groups() }

// SaveGroup makes or updates a group template.
func (s *Service) SaveGroup(name string, journal bool) (GroupTemplate, error) {
	return s.book.SaveGroup(name, journal)
}

// DeleteGroup forgets a group template that no server has.
func (s *Service) DeleteGroup(name string) error { return s.book.DeleteGroup(name) }

// ListGroupRemoval tells what removing an access group takes away.
func (s *Service) ListGroupRemoval(ctx context.Context, serverID, name string) (GroupRemoval, error) {
	return ListGroupRemoval(ctx, s.root, serverID, name)
}

// RemoveGroup runs the confirmed removal of an access group and forgets
// the server in its template.
func (s *Service) RemoveGroup(ctx context.Context, serverID, name, command string) error {
	if err := RemoveGroup(ctx, s.root, serverID, name, s.asRoot(ctx, serverID), command); err != nil {
		return err
	}
	return s.book.SetGroupServer(name, serverID, nil)
}

// Invite makes the invitation for an access user of serverID.
func (s *Service) Invite(ctx context.Context, serverID, user, ownerName string) (string, error) {
	srv, err := s.servers.Server(ctx, serverID)
	if err != nil {
		return "", err
	}
	if srv.JumpID != "" || srv.ProxyCommand != "" {
		return "", apperr.New(apperr.InvalidInput, "this server is reached through a jump server or a proxy; the member could not reach it directly")
	}
	st, err := ReadStatus(ctx, s.root, serverID, s.now())
	if err != nil {
		return "", err
	}
	if !st.Ours || !slices.Contains(st.Users, user) {
		return "", apperr.New(apperr.InvalidInput, "create the access user on this server first")
	}
	addr := net.JoinHostPort(srv.Host, strconv.Itoa(srv.Port))
	lines, err := s.hostKeys.KnownLines(addr)
	if err != nil || len(lines) == 0 {
		return "", apperr.New(apperr.InvalidInput, "Davish has no pinned host key for this server yet; connect to it first")
	}
	_, _, hk, _, _, err := ssh.ParseKnownHosts([]byte(lines[0]))
	if err != nil {
		return "", err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return "", err
	}
	inv := Invite{
		Server: serverID, Name: srv.Name, Host: srv.Host, Port: srv.Port, User: user,
		HostKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hk))), CAs: st.CAs, OwnerName: ownerName,
	}
	if me := s.me(ctx); me != "" {
		inv.Account, inv.Box = me, id.BoxPublic()
	}
	return MakeInvite(id, inv, s.now())
}

// AskView is a request as the owner's approval screen shows it.
type AskView struct {
	Ask Ask `json:"ask"`
	// Safety is the number to compare with the member's screen.
	Safety string `json:"safety"`
	// Known is set when the member is pinned; then Member is its record.
	Known  bool   `json:"known"`
	Member Member `json:"member"`
	// ServerName is the owner's name for the server, "" if unknown here.
	ServerName string `json:"serverName"`
	// Policy is what the certificate would be if approved now.
	Policy Policy `json:"policy"`
}

// OpenRequest reads a pasted or scanned request for the approval screen.
func (s *Service) OpenRequest(ctx context.Context, text string) (AskView, error) {
	ask, err := OpenRequest(text, s.now())
	if err != nil {
		return AskView{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return AskView{}, err
	}
	v := AskView{Ask: ask, Safety: SafetyNumber(id.Public(), ask.Member)}
	v.Member, v.Known = s.book.Member(ask.Identity)
	v.Known = v.Known && v.Member.Identity == ask.Member
	if srv, err := s.servers.Server(ctx, ask.Server); err == nil {
		v.ServerName = srv.Name
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(ask.Key))
	if err != nil {
		return AskView{}, ErrKeyType
	}
	v.Policy, err = Check(Request{ID: ask.ID, Member: ask.Identity, User: ask.User, Server: ask.Server, Key: key,
		Duration: time.Duration(ask.Seconds) * time.Second}, s.now())
	return v, err
}

// Pin remembers a member after the owner compared the safety number, with
// the account and box key its request carried.
func (s *Service) Pin(identity, name, account, box string) (Member, error) {
	return s.book.PinWith(identity, name, account, box, s.now())
}

// Unpin forgets a member.
func (s *Service) Unpin(fingerprint string) error { return s.book.Unpin(fingerprint) }

// Members lists the pinned members.
func (s *Service) Members() []Member { return s.book.Members() }

// Approved is a signed reply, and whether it went through the mailbox.
type Approved struct {
	Reply string `json:"reply"`
	Sent  bool   `json:"sent"`
}

// Approve signs a request after every check of spec 5 and the owner's
// biometric check where the OS has one, logs it, and returns the reply. A
// request that names its account gets the reply through the mailbox too.
func (s *Service) Approve(ctx context.Context, text string) (Approved, error) {
	reply, ask, err := s.approve(ctx, text)
	if err != nil {
		return Approved{}, err
	}
	s.mu.Lock()
	delete(s.pending, ask.ID)
	s.mu.Unlock()
	if ask.Account != "" {
		// Where a shared list for this member goes from now on.
		if m, ok := s.book.Member(ask.Identity); ok {
			_, _ = s.book.PinWith(ask.Member, m.Name, ask.Account, ask.Box, s.now())
		}
	}
	out := Approved{Reply: reply}
	if s.mail != nil && ask.Account != "" && ask.Box != "" {
		if box, err := SealBox(ask.Box, []byte(reply), s.rnd); err == nil && s.mail.Send(ctx, ask.Account, box) == nil {
			out.Sent = true
		}
	}
	return out, nil
}

func (s *Service) approve(ctx context.Context, text string) (string, Ask, error) {
	now := s.now()
	ask, err := OpenRequest(text, now)
	if err != nil {
		return "", Ask{}, err
	}
	if err := s.book.Check(ask, now); err != nil {
		return "", Ask{}, err
	}
	srv, err := s.servers.Server(ctx, ask.Server)
	if err != nil {
		return "", Ask{}, apperr.New(apperr.InvalidInput, "this request is for a server that is not on this device")
	}
	st, err := ReadStatus(ctx, s.root, ask.Server, now)
	if err != nil {
		return "", Ask{}, err
	}
	if !st.Ours || !slices.Contains(st.Users, ask.User) {
		return "", Ask{}, apperr.New(apperr.InvalidInput, "the account asked for is not an access user on this server")
	}
	if s.bio != nil && s.bio.Available() {
		if err := s.bio.Authenticate(ctx, "approve access to "+srv.Name); err != nil {
			return "", Ask{}, apperr.Wrap(apperr.LockBiometricFailed, "the fingerprint check did not pass", err)
		}
	}
	ca, err := LoadCA(s.kr)
	if err != nil {
		return "", Ask{}, err
	}
	cert, err := SignRequest(ca, ask, now, s.rnd)
	if err != nil {
		return "", Ask{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return "", Ask{}, err
	}
	reply, err := MakeReply(id, ask, cert)
	if err != nil {
		return "", Ask{}, err
	}
	m, _ := s.book.Member(ask.Identity)
	err = s.book.Record(Issued{
		Time: now, Member: ask.Identity, MemberName: m.Name, Server: ask.Server, User: ask.User,
		Expires: time.Unix(int64(cert.ValidBefore), 0), Reason: ask.Reason, Serial: cert.Serial, Request: ask.ID, //nolint:gosec // a certificate's time
	}, time.Unix(ask.Expires, 0), now)
	return reply, ask, err
}

// Log returns the issuance log, newest first.
func (s *Service) Log() []Issued { return s.book.Log() }

// PlanRevoke gives the revoke command.
func (s *Service) PlanRevoke(ctx context.Context, serverID, user string, serials []uint64) (Plan, error) {
	ca, err := s.caLine()
	if err != nil {
		return Plan{}, err
	}
	return PlanRevoke(user, serials, ca, s.asRoot(ctx, serverID))
}

// caLine is this device's CA as an authorized_keys line: the certificates
// in this device's log were signed by it.
func (s *Service) caLine() (string, error) {
	ca, err := LoadCA(s.kr)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey()))), nil
}

// Revoke runs the confirmed revoke and marks the log.
func (s *Service) Revoke(ctx context.Context, serverID, user string, serials []uint64, command string) error {
	ca, err := s.caLine()
	if err != nil {
		return err
	}
	if err := Revoke(ctx, s.root, serverID, user, serials, ca, s.asRoot(ctx, serverID), command); err != nil {
		return err
	}
	for _, n := range serials {
		if err := s.book.MarkRevoked(n); err != nil {
			return err
		}
	}
	return nil
}

// Logins reads the server's certificate logins of the last week.
func (s *Service) Logins(ctx context.Context, serverID string) ([]Login, error) {
	return Logins(ctx, s.root, serverID)
}

// InviteView is an invitation as the member's screen shows it.
type InviteView struct {
	Invite Invite `json:"invite"`
	Safety string `json:"safety"`
}

// PreviewInvite reads a pasted or scanned invitation without saving it.
func (s *Service) PreviewInvite(text string) (InviteView, error) {
	inv, err := OpenInvite(text, s.now())
	if err != nil {
		return InviteView{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return InviteView{}, err
	}
	return InviteView{Invite: inv, Safety: SafetyNumber(id.Public(), inv.Owner)}, nil
}

// AcceptInvite saves the invitation's server on this device as an access
// login, pins its host key, and makes this device's key for it.
func (s *Service) AcceptInvite(ctx context.Context, text string) (store.Server, error) {
	inv, err := OpenInvite(text, s.now())
	if err != nil {
		return store.Server{}, err
	}
	hk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(inv.HostKey))
	if err != nil {
		return store.Server{}, err
	}
	srv, err := s.servers.Save(ctx, store.Server{Name: inv.Name, Host: inv.Host, Port: inv.Port, User: inv.User, Auth: store.AuthAccess})
	if err != nil {
		return store.Server{}, err
	}
	if err := s.hostKeys.Add(net.JoinHostPort(inv.Host, strconv.Itoa(inv.Port)), hk); err != nil {
		return store.Server{}, err
	}
	if _, err := MemberKey(s.sec, srv.ID, s.rnd); err != nil {
		return store.Server{}, err
	}
	return srv, s.book.SaveInvite(srv.ID, inv)
}

// Asked is a request, and whether it went through the mailbox.
type Asked struct {
	Request string `json:"request"`
	Sent    bool   `json:"sent"`
}

// Ask makes this device's request for the access login localID, and sends
// it through the mailbox when both sides have an account.
func (s *Service) Ask(ctx context.Context, localID string, d time.Duration, reason, name string) (Asked, error) {
	inv, ok := s.book.Invite(localID)
	if !ok {
		return Asked{}, apperr.New(apperr.InvalidInput, "this server did not come from an invitation")
	}
	key, err := MemberKey(s.sec, localID, s.rnd)
	if err != nil {
		return Asked{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return Asked{}, err
	}
	me := ""
	if inv.Account != "" {
		me = s.me(ctx)
	}
	text, _, err := MakeRequest(id, inv, key, d, reason, name, me, s.now(), s.rnd)
	if err != nil {
		return Asked{}, err
	}
	out := Asked{Request: text}
	if me != "" && inv.Box != "" {
		if box, err := SealBox(inv.Box, []byte(text), s.rnd); err == nil && s.mail.Send(ctx, inv.Account, box) == nil {
			out.Sent = true
		}
	}
	return out, nil
}

// Answer takes the owner's reply for localID and stores its certificate.
func (s *Service) Answer(localID, text string) (Grant, error) {
	inv, ok := s.book.Invite(localID)
	if !ok {
		return Grant{}, apperr.New(apperr.InvalidInput, "this server did not come from an invitation")
	}
	rep, err := OpenReply(text, inv)
	if err != nil {
		return Grant{}, err
	}
	return SaveGrant(s.sec, localID, rep.Cert, s.now())
}

// Grant reads the certificate this device holds for localID.
func (s *Service) Grant(localID string) (Grant, error) {
	g, err := LoadGrant(s.sec, localID)
	if errors.Is(err, store.ErrNoSecret) {
		return Grant{}, nil
	}
	return g, err
}

// Inbox is what one look at the mailbox found.
type Inbox struct {
	// Requests is how many requests now wait for this owner's approval.
	Requests int `json:"requests"`
	// Granted lists the local server ids that just got a certificate.
	Granted []string `json:"granted"`
	// Lists is how many shared lists arrived newer than the ones kept.
	Lists int `json:"lists"`
}

// CheckInbox reads the mailbox once: a request waits in Pending for the
// owner; a reply from the owner of an invitation this device accepted is
// saved as that server's certificate. Every message is deleted from the
// server once read, whether it was used or not: one that does not open or
// check is dropped.
func (s *Service) CheckInbox(ctx context.Context) (Inbox, error) {
	out := Inbox{Granted: []string{}}
	if s.mail == nil {
		return out, nil
	}
	msgs, err := s.mail.List(ctx)
	if err != nil {
		return out, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return out, err
	}
	now := s.now()
	for _, m := range msgs {
		if text, err := id.OpenBox(m.Body); err == nil {
			s.take(string(text), now, &out)
		}
		_ = s.mail.Delete(ctx, m.ID)
	}
	out.Requests = len(s.Pending())
	return out, nil
}

// take handles one opened message.
func (s *Service) take(text string, now time.Time, out *Inbox) {
	switch {
	case strings.HasPrefix(text, prefix+"request."):
		ask, err := OpenRequest(text, now)
		if err != nil {
			return
		}
		s.mu.Lock()
		if len(s.pending) < 50 {
			s.pending[ask.ID] = text
		}
		s.mu.Unlock()
	case strings.HasPrefix(text, prefix+"list."):
		l, err := OpenList(text)
		if err != nil {
			return
		}
		fp := identityFingerprint(l.Owner)
		for _, inv := range s.book.Invites() {
			if identityFingerprint(inv.Owner) == fp {
				if saved, err := s.book.SaveShared(l); err == nil && saved {
					out.Lists++
				}
				return
			}
		}
	case strings.HasPrefix(text, prefix+"reply."):
		for localID, inv := range s.book.Invites() {
			rep, err := OpenReply(text, inv)
			if err != nil {
				continue
			}
			if _, err := SaveGrant(s.sec, localID, rep.Cert, now); err == nil {
				out.Granted = append(out.Granted, localID)
			}
			return
		}
	}
}

// Pending lists the requests that came through the mailbox and still wait,
// as their texts; expired ones are dropped.
func (s *Service) Pending() []string {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for id, text := range s.pending {
		if _, err := OpenRequest(text, now); err != nil {
			delete(s.pending, id)
			continue
		}
		out = append(out, text)
	}
	slices.Sort(out)
	return out
}

// WatchInbox looks at the mailbox every interval until ctx ends, skipping
// the turns where ready says no (the app is locked), and calls found when a
// request arrived or a certificate was saved. Without an account each look
// ends at once.
func (s *Service) WatchInbox(ctx context.Context, interval time.Duration, ready func() bool, found func(Inbox)) {
	if s.mail == nil {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	seen := 0
	for {
		if ready() {
			if in, err := s.CheckInbox(ctx); err == nil {
				if in.Requests > seen || len(in.Granted) > 0 || in.Lists > 0 {
					found(in)
				}
				seen = in.Requests
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Shared is a list an owner shared with this device, as the app shows it.
type Shared struct {
	Owner string     `json:"owner"`
	List  SharedList `json:"list"`
}

// SharedWithMe lists what owners shared with this device.
func (s *Service) SharedWithMe() []Shared {
	var out []Shared
	for fp, l := range s.book.SharedLists() {
		out = append(out, Shared{Owner: fp, List: l})
	}
	slices.SortFunc(out, func(a, b Shared) int { return strings.Compare(a.List.OwnerName, b.List.OwnerName) })
	return out
}

// Share sends members the list, signed and sealed to each; it returns the
// fingerprints of the members it went to. A member without an account or
// box key (it never asked through the account) is left out.
func (s *Service) Share(ctx context.Context, members []string, l SharedList) ([]string, error) {
	if s.mail == nil || s.me(ctx) == "" {
		return nil, apperr.New(apperr.InvalidInput, "sign in to davish.app to share a list")
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return nil, err
	}
	text, err := MakeList(id, l, s.now())
	if err != nil {
		return nil, err
	}
	sent := []string{}
	for _, fp := range members {
		m, ok := s.book.Member(fp)
		if !ok || m.Account == "" || m.Box == "" {
			continue
		}
		box, err := SealBox(m.Box, []byte(text), s.rnd)
		if err != nil {
			continue
		}
		if err := s.mail.Send(ctx, m.Account, box); err == nil {
			sent = append(sent, fp)
		}
	}
	return sent, nil
}

// SharedServers builds the shared entries of the owner's servers ids, with
// their pinned host keys; secrets, key paths and proxies never go in.
func (s *Service) SharedServers(ctx context.Context, ids []string) ([]SharedServer, error) {
	var out []SharedServer
	for _, id := range ids {
		srv, err := s.servers.Server(ctx, id)
		if err != nil {
			return nil, err
		}
		e := SharedServer{Name: srv.Name, Host: srv.Host, Port: srv.Port, User: srv.User, Group: srv.Group}
		if lines, err := s.hostKeys.KnownLines(net.JoinHostPort(srv.Host, strconv.Itoa(srv.Port))); err == nil && len(lines) > 0 {
			if _, _, hk, _, _, err := ssh.ParseKnownHosts([]byte(lines[0])); err == nil {
				e.HostKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hk)))
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// AddShared saves one server of a shared list on this device, logging in
// the default way (the agent and the usual keys), and pins its host key
// when the list carried one.
func (s *Service) AddShared(ctx context.Context, owner string, index int) (store.Server, error) {
	l, ok := s.book.SharedLists()[owner]
	if !ok || index < 0 || index >= len(l.Servers) {
		return store.Server{}, apperr.New(apperr.NotFound, "no such shared server")
	}
	e := l.Servers[index]
	srv, err := s.servers.Save(ctx, store.Server{Name: e.Name, Host: e.Host, Port: e.Port, User: e.User, Group: e.Group, Auth: store.AuthAgent})
	if err != nil {
		return store.Server{}, err
	}
	if e.HostKey != "" {
		if hk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(e.HostKey)); err == nil {
			if err := s.hostKeys.Add(net.JoinHostPort(e.Host, strconv.Itoa(e.Port)), hk); err != nil {
				return srv, err
			}
		}
	}
	return srv, nil
}
