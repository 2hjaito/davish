package access

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"time"

	"davish/internal/apperr"
)

// Group invitations (ADR 0054, step 3). The owner invites a named person
// into an access group with a QR code or a link; the link may go by email,
// so it holds no secret and nothing about any server: only who invites,
// into which group, whom, until when, and where to send the answer. The
// person's device answers with a join request signed by its own identity.
// The owner compares the 12-digit safety number with the person over
// another channel before the join can be approved (threat G1); each
// invitation is accepted once.

const (
	// GroupInviteTTL is how long a group invitation may be used by default.
	GroupInviteTTL = 3 * 24 * time.Hour
	// MaxGroupInviteTTL is the longest the owner may choose.
	MaxGroupInviteTTL = 7 * 24 * time.Hour
	// JoinTTL is how long a join request may wait: long enough for the
	// owner to reach the person and compare the safety number.
	JoinTTL = 24 * time.Hour
	// JoinLink starts the link form of a group invitation. Everything after
	// # stays in the browser: the web server never receives it.
	JoinLink = "https://davish.app/join#"
)

// GroupInvite is the owner's invitation of one person into one group.
type GroupInvite struct {
	ID        string `json:"id"`
	Group     string `json:"group"`
	Person    string `json:"person"`
	Owner     string `json:"owner"`
	OwnerName string `json:"ownerName"`
	Expires   int64  `json:"expires"`
	Account   string `json:"account,omitempty"`
	Box       string `json:"box,omitempty"`
}

func (g GroupInvite) check() error {
	if len(g.ID) != 32 {
		return apperr.New(apperr.InvalidInput, "this invitation is damaged")
	}
	if _, err := hex.DecodeString(g.ID); err != nil {
		return apperr.New(apperr.InvalidInput, "this invitation is damaged")
	}
	if !ValidGroup(g.Group) {
		return ErrGroup
	}
	if strings.TrimSpace(g.Person) == "" || !cleanText(g.Person, maxName) || !cleanText(g.OwnerName, maxName) {
		return apperr.New(apperr.InvalidInput, "the invitation needs the person's name, at most 64 characters")
	}
	if !mailboxFields(g.Account, g.Box) {
		return apperr.New(apperr.InvalidInput, "the invitation's account details are not valid")
	}
	return nil
}

// MakeGroupInvite seals an invitation of person into group, valid for ttl
// (GroupInviteTTL when zero, at most MaxGroupInviteTTL).
func MakeGroupInvite(id *Identity, g GroupInvite, ttl time.Duration, now time.Time, rnd io.Reader) (string, GroupInvite, error) {
	if ttl <= 0 {
		ttl = GroupInviteTTL
	}
	if ttl > MaxGroupInviteTTL {
		return "", GroupInvite{}, apperr.New(apperr.InvalidInput, "an invitation lasts at most 7 days")
	}
	var b [16]byte
	if _, err := io.ReadFull(rnd, b[:]); err != nil {
		return "", GroupInvite{}, err
	}
	g.ID = hex.EncodeToString(b[:])
	g.Owner = id.Public()
	g.Person = strings.TrimSpace(g.Person)
	g.Expires = now.Add(ttl).Unix()
	if err := g.check(); err != nil {
		return "", GroupInvite{}, err
	}
	text, err := seal(id, "ginvite", g)
	return text, g, err
}

// unlink takes the sealed text out of a link, so a pasted link and a
// scanned code read the same.
func unlink(text string) string {
	text = strings.TrimSpace(text)
	if i := strings.Index(text, "#"); i >= 0 && strings.HasPrefix(text, "http") {
		return text[i+1:]
	}
	return text
}

// OpenGroupInvite checks a group invitation, or its link: the signature by
// the owner key it carries and the expiry. The person's device shows the
// safety number with it.
func OpenGroupInvite(text string, now time.Time) (GroupInvite, error) {
	body, sig, err := open(unlink(text), "ginvite")
	if err != nil {
		return GroupInvite{}, err
	}
	var g GroupInvite
	if err := json.Unmarshal(body, &g); err != nil {
		return GroupInvite{}, apperr.New(apperr.InvalidInput, "this invitation is damaged")
	}
	if err := verify(g.Owner, "ginvite", body, sig); err != nil {
		return GroupInvite{}, err
	}
	if err := g.check(); err != nil {
		return GroupInvite{}, err
	}
	if now.Unix() > g.Expires {
		return GroupInvite{}, apperr.New(apperr.InvalidInput, "this invitation has expired; ask for a new one")
	}
	return g, nil
}

// Join is the person's answer to a group invitation.
type Join struct {
	ID      string `json:"id"`
	Invite  string `json:"invite"`
	Group   string `json:"group"`
	Member  string `json:"member"`
	Name    string `json:"name"`
	Expires int64  `json:"expires"`
	Account string `json:"account,omitempty"`
	Box     string `json:"box,omitempty"`
	// Identity is the member's fingerprint, filled in when opened.
	Identity string `json:"-"`
}

// MakeJoin seals this device's answer to g. account, when set, lets the
// owner send the server invitations through the mailbox.
func MakeJoin(id *Identity, g GroupInvite, name, account string, now time.Time, rnd io.Reader) (string, Join, error) {
	var b [16]byte
	if _, err := io.ReadFull(rnd, b[:]); err != nil {
		return "", Join{}, err
	}
	j := Join{
		ID: hex.EncodeToString(b[:]), Invite: g.ID, Group: g.Group, Member: id.Public(),
		Name: strings.TrimSpace(name), Expires: now.Add(JoinTTL).Unix(),
	}
	if account != "" {
		j.Account, j.Box = account, id.BoxPublic()
	}
	if !cleanText(j.Name, maxName) {
		return "", Join{}, apperr.New(apperr.InvalidInput, "the name is too long")
	}
	text, err := seal(id, "join", j)
	return text, j, err
}

// OpenJoin checks a join request's signature (by the member identity it
// carries) and expiry. Whether it answers an invitation of this device, not
// yet used, is the Book's call.
func OpenJoin(text string, now time.Time) (Join, error) {
	body, sig, err := open(text, "join")
	if err != nil {
		return Join{}, err
	}
	var j Join
	if err := json.Unmarshal(body, &j); err != nil {
		return Join{}, apperr.New(apperr.InvalidInput, "this request is damaged")
	}
	if err := verify(j.Member, "join", body, sig); err != nil {
		return Join{}, err
	}
	if now.Unix() > j.Expires || j.Expires > now.Add(JoinTTL+time.Minute).Unix() {
		return Join{}, apperr.New(apperr.InvalidInput, "this request has expired; ask for a new one")
	}
	if !ValidGroup(j.Group) || !cleanText(j.Name, maxName) || !mailboxFields(j.Account, j.Box) {
		return Join{}, apperr.New(apperr.InvalidInput, "this request is damaged")
	}
	j.Identity = identityFingerprint(j.Member)
	return j, nil
}
