package access

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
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
	// accountPending are account requests from the mailbox, by id (ADR 0057).
	accountPending map[string]string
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
	return &Service{root: root, keys: keys, kr: kr, sec: sec, servers: servers, hostKeys: hostKeys, bio: bio, book: b, now: time.Now, rnd: rand.Reader, pending: map[string]string{}, accountPending: map[string]string{}}, nil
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
	return s.deliver(ctx, ask, reply), nil
}

func (s *Service) approve(ctx context.Context, text string) (string, Ask, error) {
	ask, srvName, err := s.checkAsk(ctx, text, s.now())
	if err != nil {
		return "", Ask{}, err
	}
	if err := s.authenticate(ctx, "approve access to "+srvName); err != nil {
		return "", Ask{}, err
	}
	reply, err := s.signAsk(ask, s.now())
	return reply, ask, err
}

// checkAsk runs every check of spec 5 on a request before it may be
// signed, and returns it with the owner's name for its server.
func (s *Service) checkAsk(ctx context.Context, text string, now time.Time) (Ask, string, error) {
	ask, err := OpenRequest(text, now)
	if err != nil {
		return Ask{}, "", err
	}
	if err := s.book.Check(ask, now); err != nil {
		return Ask{}, "", err
	}
	srv, err := s.servers.Server(ctx, ask.Server)
	if err != nil {
		return Ask{}, "", apperr.New(apperr.InvalidInput, "this request is for a server that is not on this device")
	}
	st, err := ReadStatus(ctx, s.root, ask.Server, now)
	if err != nil {
		return Ask{}, "", err
	}
	if !st.Ours || !slices.Contains(st.Users, ask.User) {
		return Ask{}, "", apperr.New(apperr.InvalidInput, "the account asked for is not an access user on this server")
	}
	return ask, srv.Name, nil
}

// authenticate asks for the owner's fingerprint or face where the OS has
// it, once for what is about to be signed.
func (s *Service) authenticate(ctx context.Context, reason string) error {
	if s.bio != nil && s.bio.Available() {
		if err := s.bio.Authenticate(ctx, reason); err != nil {
			return apperr.Wrap(apperr.LockBiometricFailed, "the fingerprint check did not pass", err)
		}
	}
	return nil
}

// signAsk signs a checked request, logs the certificate and seals the reply.
func (s *Service) signAsk(ask Ask, now time.Time) (string, error) {
	ca, err := LoadCA(s.kr)
	if err != nil {
		return "", err
	}
	cert, err := SignRequest(ca, ask, now, s.rnd)
	if err != nil {
		return "", err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return "", err
	}
	reply, err := MakeReply(id, ask, cert)
	if err != nil {
		return "", err
	}
	m, _ := s.book.Member(ask.Identity)
	err = s.book.Record(Issued{
		Time: now, Member: ask.Identity, MemberName: m.Name, Server: ask.Server, User: ask.User,
		Expires: time.Unix(int64(cert.ValidBefore), 0), Reason: ask.Reason, Serial: cert.Serial, Request: ask.ID, //nolint:gosec // a certificate's time
	}, time.Unix(ask.Expires, 0), now)
	return reply, err
}

// deliver forgets a signed request from the waiting list, notes the
// member's account, and sends the reply through the mailbox when it can.
func (s *Service) deliver(ctx context.Context, ask Ask, reply string) Approved {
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
	return out
}

// ApproveResult is one request of a batch: its reply, or why it was not
// signed.
type ApproveResult struct {
	Text  string `json:"text"`
	Reply string `json:"reply,omitempty"`
	Sent  bool   `json:"sent,omitempty"`
	Error string `json:"error,omitempty"`
}

// maxBatch bounds how many requests one approval signs.
const maxBatch = 20

// ApproveMany signs several requests with one fingerprint check (ADR 0054,
// step 4). Each is checked as Approve checks one, before the check and
// again just before it is signed (the hourly limit counts the ones signed
// a moment before); each gets its own certificate, serial and log line.
func (s *Service) ApproveMany(ctx context.Context, texts []string) ([]ApproveResult, error) {
	if len(texts) == 0 || len(texts) > maxBatch {
		return nil, apperr.New(apperr.InvalidInput, "choose between 1 and 20 requests")
	}
	now := s.now()
	out := make([]ApproveResult, len(texts))
	asks := make([]*Ask, len(texts))
	ok := 0
	for i, text := range texts {
		out[i].Text = text
		ask, _, err := s.checkAsk(ctx, text, now)
		if err != nil {
			out[i].Error = errText(err)
			continue
		}
		asks[i] = &ask
		ok++
	}
	if ok == 0 {
		return out, nil
	}
	if err := s.authenticate(ctx, fmt.Sprintf("approve %d access requests", ok)); err != nil {
		return nil, err
	}
	for i, ask := range asks {
		if ask == nil {
			continue
		}
		now := s.now()
		if err := s.book.Check(*ask, now); err != nil {
			out[i].Error = errText(err)
			continue
		}
		reply, err := s.signAsk(*ask, now)
		if err != nil {
			out[i].Error = errText(err)
			continue
		}
		d := s.deliver(ctx, *ask, reply)
		out[i].Reply, out[i].Sent = d.Reply, d.Sent
	}
	return out, nil
}

// PendingView is a waiting request as the owner's list shows it.
type PendingView struct {
	Text string  `json:"text"`
	View AskView `json:"view"`
	// Group is the access group its member joined, "" for none.
	Group string `json:"group,omitempty"`
	// Error says why it cannot be approved as it is, "" when it can.
	Error string `json:"error,omitempty"`
}

// PendingViews reads the waiting requests for the owner's list.
func (s *Service) PendingViews(ctx context.Context) []PendingView {
	out := []PendingView{}
	for _, text := range s.Pending() {
		v, err := s.OpenRequest(ctx, text)
		p := PendingView{Text: text, View: v, Group: v.Member.Group}
		if err != nil {
			p.Error = errText(err)
		}
		out = append(out, p)
	}
	return out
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
	if err := s.book.SaveInvite(srv.ID, inv); err != nil {
		return store.Server{}, err
	}
	return srv, s.book.DropOffer(text)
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
	// Joins is how many join requests now wait for this owner, and Offers
	// how many server invitations wait for this member (ADR 0054).
	Joins  int `json:"joins"`
	Offers int `json:"offers"`
	// Accounts is how many account requests wait for this owner, and
	// Approved the local server ids whose owner just added this device's
	// key (ADR 0057).
	Accounts int      `json:"accounts"`
	Approved []string `json:"approved"`
}

// CheckInbox reads the mailbox once: a request waits in Pending for the
// owner; a reply from the owner of an invitation this device accepted is
// saved as that server's certificate. Every message is deleted from the
// server once read, whether it was used or not: one that does not open or
// check is dropped.
func (s *Service) CheckInbox(ctx context.Context) (Inbox, error) {
	out := Inbox{Granted: []string{}, Approved: []string{}}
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
	out.Joins = len(s.book.Joins(now))
	out.Offers = len(s.book.Offers(now))
	out.Accounts = len(s.PendingAccounts())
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
	case strings.HasPrefix(text, prefix+"join."):
		// Kept only when it answers an invitation of this device.
		j, err := OpenJoin(text, now)
		if err != nil {
			return
		}
		if _, err := s.book.GroupInviteFor(j, now); err == nil {
			_ = s.book.SaveJoin(j, text)
		}
	case strings.HasPrefix(text, prefix+"invite."):
		// A server invitation, kept only from an owner whose group
		// invitation this device answered; adding it is the person's call.
		inv, err := OpenInvite(text, now)
		if err == nil && s.book.JoinedOwner(identityFingerprint(inv.Owner)) {
			_ = s.book.SaveOffer(text)
		}
	case strings.HasPrefix(text, prefix+"account-request."):
		// Kept only when it answers an unused invitation of this device.
		ask, err := s.checkAccountAsk(text)
		if err != nil {
			return
		}
		s.mu.Lock()
		if len(s.accountPending) < 50 {
			s.accountPending[ask.ID] = text
		}
		s.mu.Unlock()
	case strings.HasPrefix(text, prefix+"account-reply."):
		for localID, approved := range s.book.AccountJoins() {
			inv, _ := s.book.AccountJoin(localID)
			if approved {
				continue
			}
			if _, err := OpenAccountReply(text, inv); err == nil && s.book.ApproveAccountJoin(localID) == nil {
				out.Approved = append(out.Approved, localID)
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
	seen, seenAccounts := 0, 0
	for {
		if ready() {
			if in, err := s.CheckInbox(ctx); err == nil {
				if in.Requests > seen || len(in.Granted) > 0 || in.Lists > 0 || in.Accounts > seenAccounts || len(in.Approved) > 0 {
					found(in)
				}
				seen, seenAccounts = in.Requests, in.Accounts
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

// GroupInvited is a group invitation, as text for a QR code and as a link.
type GroupInvited struct {
	Text    string `json:"text"`
	Link    string `json:"link"`
	Expires int64  `json:"expires"`
}

// InviteToGroup invites person into group for days (1–7, 3 when zero).
// The group must be one of this device's templates.
func (s *Service) InviteToGroup(ctx context.Context, group, person, ownerName string, days int) (GroupInvited, error) {
	if !slices.ContainsFunc(s.book.Groups(), func(g GroupTemplate) bool { return g.Name == group }) {
		return GroupInvited{}, apperr.New(apperr.InvalidInput, "make the group first")
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return GroupInvited{}, err
	}
	g := GroupInvite{Group: group, Person: person, OwnerName: strings.TrimSpace(ownerName)}
	if me := s.me(ctx); me != "" {
		g.Account, g.Box = me, id.BoxPublic()
	}
	text, g, err := MakeGroupInvite(id, g, time.Duration(days)*24*time.Hour, s.now(), s.rnd)
	if err != nil {
		return GroupInvited{}, err
	}
	if err := s.book.RecordGroupInvite(g); err != nil {
		return GroupInvited{}, err
	}
	return GroupInvited{Text: text, Link: JoinLink + text, Expires: g.Expires}, nil
}

// JoinView is a join request as the owner's screen shows it.
type JoinView struct {
	Join Join `json:"join"`
	// Person is the name the owner gave the invitation.
	Person string `json:"person"`
	// Safety is the number to compare with the person, over a channel other
	// than the one the link went by.
	Safety string `json:"safety"`
	// Known is set once the owner confirmed the numbers match.
	Known bool `json:"known"`
}

// OpenJoin reads a join request for the owner: it must answer an unused,
// unexpired invitation of this device.
func (s *Service) OpenJoin(text string) (JoinView, error) {
	now := s.now()
	j, err := OpenJoin(text, now)
	if err != nil {
		return JoinView{}, err
	}
	g, err := s.book.GroupInviteFor(j, now)
	if err != nil {
		return JoinView{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return JoinView{}, err
	}
	_, known := s.book.Member(j.Identity)
	return JoinView{Join: j, Person: g.Person, Safety: SafetyNumber(id.Public(), j.Member), Known: known}, nil
}

// MatchJoin records that the owner compared the safety number with the
// person: the member's identity is pinned under the invitation's name.
func (s *Service) MatchJoin(text string) (Member, error) {
	v, err := s.OpenJoin(text)
	if err != nil {
		return Member{}, err
	}
	return s.book.PinWith(v.Join.Member, v.Person, v.Join.Account, v.Join.Box, s.now())
}

// ApproveJoin puts the person into the group and uses up the invitation.
// It grants nothing on a server yet: each access user is made with its own
// confirmation, and each certificate is still approved on its own.
func (s *Service) ApproveJoin(text string) (Member, error) {
	j, err := OpenJoin(text, s.now())
	if err != nil {
		return Member{}, err
	}
	return s.book.AcceptJoin(j, s.now())
}

// PendingJoins lists the join requests waiting for this owner.
func (s *Service) PendingJoins() []string { return s.book.Joins(s.now()) }

// SendInvite makes the invitation for user on serverID for the member
// with fingerprint fp, records the user as that member's, and sends it
// through the mailbox when both sides have an account.
func (s *Service) SendInvite(ctx context.Context, serverID, user, fp, ownerName string) (Asked, error) {
	m, ok := s.book.Member(fp)
	if !ok {
		return Asked{}, apperr.New(apperr.InvalidInput, "no such member")
	}
	text, err := s.Invite(ctx, serverID, user, ownerName)
	if err != nil {
		return Asked{}, err
	}
	if err := s.book.SetMemberUser(fp, serverID, user); err != nil {
		return Asked{}, err
	}
	out := Asked{Request: text}
	if m.Account != "" && m.Box != "" && s.mail != nil && s.me(ctx) != "" {
		if box, err := SealBox(m.Box, []byte(text), s.rnd); err == nil && s.mail.Send(ctx, m.Account, box) == nil {
			out.Sent = true
		}
	}
	return out, nil
}

// GroupInviteView is a group invitation as the person's screen shows it.
type GroupInviteView struct {
	Invite GroupInvite `json:"invite"`
	Safety string      `json:"safety"`
}

// PreviewGroupInvite reads a group invitation, or its link, without
// answering it.
func (s *Service) PreviewGroupInvite(text string) (GroupInviteView, error) {
	g, err := OpenGroupInvite(text, s.now())
	if err != nil {
		return GroupInviteView{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return GroupInviteView{}, err
	}
	return GroupInviteView{Invite: g, Safety: SafetyNumber(id.Public(), g.Owner)}, nil
}

// JoinGroup answers a group invitation under name, and sends the answer
// through the mailbox when both sides have an account.
func (s *Service) JoinGroup(ctx context.Context, text, name string) (Asked, error) {
	g, err := OpenGroupInvite(text, s.now())
	if err != nil {
		return Asked{}, err
	}
	id, err := LoadIdentity(s.kr, s.rnd)
	if err != nil {
		return Asked{}, err
	}
	me := ""
	if g.Account != "" {
		me = s.me(ctx)
	}
	join, _, err := MakeJoin(id, g, name, me, s.now(), s.rnd)
	if err != nil {
		return Asked{}, err
	}
	if err := s.book.SaveJoined(g); err != nil {
		return Asked{}, err
	}
	out := Asked{Request: join}
	if me != "" && g.Box != "" {
		if box, err := SealBox(g.Box, []byte(join), s.rnd); err == nil && s.mail.Send(ctx, g.Account, box) == nil {
			out.Sent = true
		}
	}
	return out, nil
}

// Offers lists the server invitations waiting for this member.
func (s *Service) Offers() []string { return s.book.Offers(s.now()) }

// DropOffer forgets a server invitation without adding it.
func (s *Service) DropOffer(text string) error { return s.book.DropOffer(text) }

// errText is what a batch result says of err: an app error's message.
func errText(err error) string {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Message
	}
	return err.Error()
}
