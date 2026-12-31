package access

import (
	"encoding/json"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/store"
)

// The shared list (step 8 of ADR 0051): an owner sends known members the
// servers and saved commands a team uses, as an address book. It is signed
// by the owner's identity and sealed to each member's box key, and carries
// no secret: no password, key, key path or proxy. A member's device takes a
// list only from an owner whose invitation it accepted, keeps the newest
// one, and adds nothing on its own: the person adds the servers and
// commands they want, and a command is never run by arriving.

const (
	maxShared        = 100
	maxSharedCommand = 4 << 10
)

// SharedServer is one server of a shared list.
type SharedServer struct {
	Name    string `json:"name"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
	User    string `json:"user"`
	HostKey string `json:"hostKey,omitempty"`
	Group   string `json:"group,omitempty"`
	Notes   string `json:"notes,omitempty"`
}

// SharedCommand is one saved command of a shared list.
type SharedCommand struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	Tags    []string `json:"tags,omitempty"`
}

// SharedList is what an owner shares.
type SharedList struct {
	// Version grows with each list an owner sends; a member keeps the
	// highest it has seen per owner.
	Version   int64           `json:"version"`
	Owner     string          `json:"owner"`
	OwnerName string          `json:"ownerName"`
	Servers   []SharedServer  `json:"servers"`
	Commands  []SharedCommand `json:"commands"`
}

func (l SharedList) check() error {
	if len(l.Servers) > maxShared || len(l.Commands) > maxShared || !cleanText(l.OwnerName, maxName) {
		return apperr.New(apperr.InvalidInput, "the shared list is too large")
	}
	for _, s := range l.Servers {
		if !cleanText(s.Name, maxName) || !store.ValidHost(s.Host) || s.Port < 1 || s.Port > 65535 ||
			!store.ValidUser(s.User) || !cleanText(s.Group, maxName) || len(s.Notes) > 2000 {
			return apperr.New(apperr.InvalidInput, "a shared server is not valid")
		}
		if s.HostKey != "" {
			if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(s.HostKey)); err != nil {
				return apperr.New(apperr.InvalidInput, "a shared host key is not valid")
			}
		}
	}
	for _, c := range l.Commands {
		if !cleanText(c.Name, maxName) || len(c.Command) == 0 || len(c.Command) > maxSharedCommand || len(c.Tags) > 20 ||
			strings.ContainsFunc(c.Command, func(r rune) bool { return r < 0x20 && r != '\t' && r != '\n' }) {
			return apperr.New(apperr.InvalidInput, "a shared command is not valid")
		}
		for _, tag := range c.Tags {
			if !cleanText(tag, 40) {
				return apperr.New(apperr.InvalidInput, "a shared command is not valid")
			}
		}
	}
	return nil
}

// MakeList seals l, signed by id; its Version is the time it was made.
func MakeList(id *Identity, l SharedList, now time.Time) (string, error) {
	l.Owner = id.Public()
	l.Version = now.UnixNano()
	if l.Servers == nil {
		l.Servers = []SharedServer{}
	}
	if l.Commands == nil {
		l.Commands = []SharedCommand{}
	}
	if err := l.check(); err != nil {
		return "", err
	}
	return seal(id, "list", l)
}

// OpenList checks a list's signature against the owner it names. Whether
// that owner is one this device trusts is the caller's call.
func OpenList(text string) (SharedList, error) {
	body, sig, err := open(text, "list")
	if err != nil {
		return SharedList{}, err
	}
	var l SharedList
	if err := json.Unmarshal(body, &l); err != nil {
		return SharedList{}, apperr.New(apperr.InvalidInput, "this list is damaged")
	}
	if err := verify(l.Owner, "list", body, sig); err != nil {
		return SharedList{}, err
	}
	return l, l.check()
}
