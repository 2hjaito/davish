// Package users lists and creates the Linux accounts of a server (ADR 0057):
// real accounts with a fixed SSH key, unlike the short-lived certificates of
// internal/access. Every change is a script shown before it runs and checked
// against what was confirmed; a failure part way undoes what it did.
package users

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
	"davish/internal/sudo"
)

const app = "users"

// Mark is the group every account Davish made belongs to, so the list can
// tell them from the others.
const Mark = "davish-users"

// Runner runs a line as root on a server and records it in the audit log:
// sudo.Keeper, or a plain runner when the login is root.
type Runner interface {
	Run(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error)
	State(ctx context.Context, serverID string) (string, error)
}

// Service is safe for concurrent use.
type Service struct {
	root  Runner
	plain LineRunner
}

// New returns the service.
func New(root Runner) *Service { return &Service{root: root} }

// User is one person's account on a server.
type User struct {
	Name  string `json:"name"`
	UID   int    `json:"uid"`
	Home  string `json:"home"`
	Shell string `json:"shell"`
	// Groups are its groups, its own first.
	Groups []string `json:"groups"`
	// Keys is the number of keys in its authorized_keys; -1 when the file
	// is a link or could not be read.
	Keys int `json:"keys"`
	// Locked is a password that cannot be used (login by key only).
	Locked bool `json:"locked"`
	// Expires is the day the account stops, "" for never (YYYY-MM-DD).
	Expires string `json:"expires"`
	// Davish is an account Davish made (it is in Mark).
	Davish bool `json:"davish"`
	// Login is whether sshd lets it in: yes, no, unknown (see Listing).
	Login string `json:"login"`
}

// listLine prints one line per person's account, changing nothing. UID_MIN
// and UID_MAX come from login.defs, as useradd reads them.
const listLine = `set -u
min=$(awk '$1=="UID_MIN"{print $2}' /etc/login.defs 2>/dev/null); min=${min:-1000}
max=$(awk '$1=="UID_MAX"{print $2}' /etc/login.defs 2>/dev/null); max=${max:-60000}
getent passwd | awk -F: -v min="$min" -v max="$max" '$3>=min && $3<=max {print $1":"$3":"$6":"$7}' | while IFS=: read -r n uid home sh; do
  k=-1; f="$home/.ssh/authorized_keys"
  if [ ! -e "$f" ]; then k=0; elif [ -f "$f" ] && [ ! -L "$f" ] && [ ! -L "$home/.ssh" ]; then k=$(grep -cE '^[^#[:space:]]' "$f" 2>/dev/null || echo 0); fi
  st=$(passwd -S "$n" 2>/dev/null | awk '{print $2}')
  ex=$(chage -l "$n" 2>/dev/null | awk -F': ' '/^Account expires/{print $2}')
  printf 'U\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$n" "$uid" "$home" "$sh" "$(id -Gn "$n" 2>/dev/null)" "$k" "$st" "$ex"
done
sshd -T 2>/dev/null | awk 'tolower($1)=="allowusers"||tolower($1)=="allowgroups"{v=$2; for(i=3;i<=NF;i++) v=v" "$i; print "S\t"tolower($1)"\t"v}'
echo DAVISH_LISTED`

// Listing is a server's people's accounts and who its sshd lets log in.
type Listing struct {
	Users []User `json:"users"`
	// AllowUsers and AllowGroups are sshd's, as sshd -T gives them; when
	// either is set, an account outside them cannot log in at all.
	AllowUsers  []string `json:"allowUsers"`
	AllowGroups []string `json:"allowGroups"`
}

// List reads the people's accounts of a server.
func (s *Service) List(ctx context.Context, serverID string) (Listing, error) {
	res, err := s.root.Run(ctx, serverID, app, listLine, nil)
	if err != nil {
		return Listing{}, err
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_LISTED") {
		return Listing{}, apperr.New(apperr.Internal, "the account list could not be read")
	}
	return ParseList(res.Stdout), nil
}

// ParseList reads listLine's output.
func ParseList(out []byte) Listing {
	ls := Listing{Users: []User{}, AllowUsers: []string{}, AllowGroups: []string{}}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Split(l, "\t")
		if len(f) == 3 && f[0] == "S" {
			switch f[1] {
			case "allowusers":
				ls.AllowUsers = append(ls.AllowUsers, strings.Fields(f[2])...)
			case "allowgroups":
				ls.AllowGroups = append(ls.AllowGroups, strings.Fields(f[2])...)
			}
			continue
		}
		if len(f) != 9 || f[0] != "U" {
			continue
		}
		uid, err := strconv.Atoi(f[2])
		if err != nil {
			continue
		}
		keys, err := strconv.Atoi(strings.TrimSpace(f[6]))
		if err != nil {
			keys = -1
		}
		u := User{Name: f[1], UID: uid, Home: f[3], Shell: f[4], Groups: strings.Fields(f[5]), Keys: keys}
		// passwd -S: L is locked, NP no password; both mean no password login.
		u.Locked = f[7] == "L" || f[7] == "NP"
		for _, g := range u.Groups {
			if g == Mark {
				u.Davish = true
			}
		}
		if t, err := time.Parse("Jan 02, 2006", strings.TrimSpace(f[8])); err == nil {
			u.Expires = t.Format("2006-01-02")
		}
		ls.Users = append(ls.Users, u)
	}
	for i := range ls.Users {
		ls.Users[i].Login = ls.login(ls.Users[i])
	}
	return ls
}

// Login says whether sshd lets an account in: "yes", "no", or "unknown"
// when a pattern (* ? ! or user@host) decides it.
func (ls Listing) login(u User) string {
	if len(ls.AllowUsers) == 0 && len(ls.AllowGroups) == 0 {
		return "yes"
	}
	unknown := false
	check := func(list []string, names []string) bool {
		for _, p := range list {
			if strings.ContainsAny(p, "*?!@") {
				unknown = true
				continue
			}
			for _, n := range names {
				if p == n {
					return true
				}
			}
		}
		return false
	}
	// sshd needs both to pass when both are set.
	okU := len(ls.AllowUsers) == 0 || check(ls.AllowUsers, []string{u.Name})
	okG := len(ls.AllowGroups) == 0 || check(ls.AllowGroups, u.Groups)
	switch {
	case okU && okG:
		return "yes"
	case unknown:
		return "unknown"
	}
	return "no"
}

// Spec is an account to create.
type Spec struct {
	Name string `json:"name"`
	// Key is one public key in authorized_keys form, "" for none yet.
	Key string `json:"key"`
	// Expires is the last day of the account (YYYY-MM-DD), "" for never.
	Expires string `json:"expires"`
}

// userName is what useradd takes on every system Davish runs on, minus the
// names Davish Access keeps for itself.
var userName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

func (sp Spec) check() (key string, err error) {
	if !userName.MatchString(sp.Name) || strings.HasPrefix(sp.Name, "davish-") {
		return "", apperr.New(apperr.InvalidInput, "an account name is lower case a-z, 0-9, _ and -, up to 32, and does not start with davish-")
	}
	if sp.Expires != "" {
		if _, err := time.Parse("2006-01-02", sp.Expires); err != nil {
			return "", apperr.New(apperr.InvalidInput, "the end day is not a date")
		}
	}
	if strings.TrimSpace(sp.Key) == "" {
		return "", nil
	}
	return CleanKey(sp.Key)
}

// CleanKey reads one public key and gives it back as a plain line: no
// options (command=, from=…), which a pasted line could hide.
func CleanKey(text string) (string, error) {
	t := strings.TrimSpace(text)
	if strings.ContainsAny(t, "\r\n") {
		return "", apperr.New(apperr.InvalidInput, "paste one public key, on one line")
	}
	pk, comment, opts, rest, err := ssh.ParseAuthorizedKey([]byte(t))
	if err != nil || len(rest) > 0 {
		return "", apperr.New(apperr.InvalidInput, "this is not an SSH public key")
	}
	if len(opts) > 0 {
		return "", apperr.New(apperr.InvalidInput, "the key has options in front of it; paste the key alone")
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk)))
	if c := strings.TrimSpace(comment); c != "" && isPlain(c) {
		line += " " + c
	}
	return line, nil
}

// isPlain keeps a key's comment only when it is ordinary printable text.
func isPlain(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f || r == '\'' {
			return false
		}
	}
	return len(s) <= 100
}

// Plan is what the confirmation shows: the command, and the same for the
// Terminal.
type Plan struct {
	Command  string `json:"command"`
	Terminal string `json:"terminal"`
}

func form(line string, root bool) Plan {
	if root {
		return Plan{Command: "sh -c " + shellx.Quote(line), Terminal: "sh -c " + shellx.Quote(line)}
	}
	return Plan{Command: "sudo -n sh -c " + shellx.Quote(line), Terminal: "sudo sh -c " + shellx.Quote(line)}
}

// createLine makes the account. Nothing that exists is changed: a name taken
// by a user or a group stops it. undo takes back what it did, and only that.
func createLine(sp Spec, key string) string {
	var b strings.Builder
	b.WriteString(`set -u
n=` + shellx.Quote(sp.Name) + `
mark=` + Mark + `
made_mark=0
undo() { pkill -KILL -u "$n" 2>/dev/null; sleep 0.2; userdel -r "$n" 2>/dev/null; [ "$made_mark" = 1 ] && groupdel "$mark" 2>/dev/null; }
getent passwd "$n" >/dev/null && { echo DAVISH_EXISTS; exit 3; }
getent group "$n" >/dev/null && { echo DAVISH_GROUP_EXISTS; exit 3; }
getent group "$mark" >/dev/null || { groupadd "$mark" && made_mark=1; } || { echo DAVISH_MARK; exit 3; }
useradd --create-home --shell /bin/bash --user-group -G "$mark" "$n" || { undo; echo DAVISH_USERADD; exit 3; }
usermod -p '*' "$n" || { undo; echo DAVISH_USERADD; exit 3; }
`)
	if sp.Expires != "" {
		b.WriteString(`chage -E ` + sp.Expires + ` "$n" || { undo; echo DAVISH_EXPIRE; exit 3; }
`)
	}
	if key != "" {
		// The home is new and the account's own, but /etc/skel could hold
		// .ssh: it must be a plain folder, and the file a plain file or none.
		b.WriteString(`h=$(getent passwd "$n" | cut -d: -f6)
[ -d "$h" ] && [ ! -L "$h" ] || { undo; echo DAVISH_HOME; exit 3; }
[ -L "$h/.ssh" ] || [ -L "$h/.ssh/authorized_keys" ] && { undo; echo DAVISH_SYMLINK; exit 3; }
install -d -o "$n" -g "$n" -m 700 "$h/.ssh" || { undo; echo DAVISH_WRITE; exit 3; }
t=$(mktemp "$h/.ssh/.davish.XXXXXX") && printf '%s\n' ` + shellx.Quote(key) + ` > "$t" && chown "$n:$n" "$t" && chmod 600 "$t" && mv -f "$t" "$h/.ssh/authorized_keys" || { undo; echo DAVISH_WRITE; exit 3; }
`)
	}
	b.WriteString(`echo DAVISH_CREATED`)
	return b.String()
}

// PlanCreate gives the command that creates sp.
func (s *Service) PlanCreate(ctx context.Context, serverID string, sp Spec) (Plan, error) {
	key, err := sp.check()
	if err != nil {
		return Plan{}, err
	}
	return form(createLine(sp, key), s.asRoot(ctx, serverID)), nil
}

// Create makes sp. command must be PlanCreate's command for it.
func (s *Service) Create(ctx context.Context, serverID string, sp Spec, command string) error {
	key, err := sp.check()
	if err != nil {
		return err
	}
	if command != form(createLine(sp, key), s.asRoot(ctx, serverID)).Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	res, err := s.root.Run(ctx, serverID, app, createLine(sp, key), nil)
	if err != nil {
		return err
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_CREATED") {
		return failure(res)
	}
	return nil
}

func (s *Service) asRoot(ctx context.Context, serverID string) bool {
	st, err := s.root.State(ctx, serverID)
	return err == nil && st == sudo.Root
}

func failure(res audit.Result) error {
	out := string(res.Stdout)
	switch {
	case strings.Contains(out, "DAVISH_EXISTS"):
		return apperr.New(apperr.InvalidInput, "an account with this name already exists")
	case strings.Contains(out, "DAVISH_GROUP_EXISTS"):
		return apperr.New(apperr.InvalidInput, "a group with this name already exists")
	case strings.Contains(out, "DAVISH_SYMLINK"), strings.Contains(out, "DAVISH_HOME"):
		return apperr.New(apperr.InvalidInput, "the new home folder holds a link where .ssh should be; nothing was kept")
	case strings.Contains(out, "DAVISH_EXPIRE"):
		return apperr.New(apperr.Internal, "the end day could not be set; nothing was kept")
	case strings.Contains(out, "DAVISH_USERADD"), strings.Contains(out, "DAVISH_MARK"):
		return apperr.New(apperr.Internal, "the account could not be created; nothing was kept")
	}
	return apperr.New(apperr.Internal, "the account could not be created; nothing was kept")
}
