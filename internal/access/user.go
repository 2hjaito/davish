package access

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// Access users (docs/access-spec.md 3.3–3.5): one Linux account per member
// on a server, view only. Linux enforces what it may do; Davish only makes it
// plain, says beforehand what it could read anyway, and removes exactly what
// it added.

// grants records, per access user, the folders it was given read access to,
// so removal takes back exactly those ACL entries (threat D12).
const grants = Dir + "/grants"

// MaxProcs is the process limit of an access user (threat D9).
const MaxProcs = 256

// maxFolders and maxFolderLen bound what a grant may name.
const (
	maxFolders   = 20
	maxFolderLen = 512
)

// refusedFolders are never granted whole: each holds secrets or the
// system itself. A folder inside them may still be chosen, except under
// refusedTrees.
var refusedFolders = []string{"/", "/root", "/etc", "/home", "/var", "/usr", "/opt", "/srv", "/boot", "/tmp"}

// refusedTrees are refused with everything under them.
var refusedTrees = []string{"/root", "/etc/ssh", "/etc/ssl/private", "/proc", "/sys", "/dev", "/run", "/boot", "/var/lib/docker", "/var/backups"}

// UserSpec is an access user to create.
type UserSpec struct {
	// Name is the account, davish-<name>.
	Name string `json:"name"`
	// Server is Davish's id of the server, for the principal.
	Server string `json:"server"`
	// Folders are read (rX) for the user, recursively, by ACL.
	Folders []string `json:"folders"`
	// Journal adds the user to systemd-journal, to read the whole journal.
	Journal bool `json:"journal"`
	// Expires is the day the account locks, zero for none.
	Expires time.Time `json:"expires"`
	// Group is the access group (ADR 0054) the user joins, "" for none. It
	// must be one Davish set up on the server.
	Group string `json:"group,omitempty"`
}

var safeFolder = regexp.MustCompile(`^/[A-Za-z0-9._@+=,:/ -]*$`)

// CheckFolder accepts an absolute, clean path of ordinary characters that
// is not a system folder or inside one (threat C6).
func CheckFolder(f string) error {
	if len(f) == 0 || len(f) > maxFolderLen || !safeFolder.MatchString(f) || path.Clean(f) != f {
		return apperr.New(apperr.InvalidInput, "a folder must be an absolute path without .., // or unusual characters")
	}
	if slices.Contains(refusedFolders, f) {
		return apperr.New(apperr.InvalidInput, f+" is too wide to share; choose a folder inside it")
	}
	for _, t := range refusedTrees {
		if f == t || strings.HasPrefix(f, t+"/") {
			return apperr.New(apperr.InvalidInput, f+" holds secrets or the system itself and cannot be shared")
		}
	}
	return nil
}

func (u UserSpec) check() (principal string, err error) {
	principal, err = Principal(u.Name, u.Server)
	if err != nil {
		return "", err
	}
	// A user's own group carries its name, so no user takes a group's.
	if strings.HasPrefix(u.Name, GroupPrefix) {
		return "", apperr.New(apperr.InvalidInput, "an access user's name may not start with "+GroupPrefix)
	}
	if u.Group != "" && !ValidGroup(u.Group) {
		return "", ErrGroup
	}
	if err := checkFolders(u.Folders); err != nil {
		return "", err
	}
	return principal, nil
}

// secretNames are files that commonly hold secrets (spec 3.4).
var secretNames = []string{
	".env", "*.env", ".env.*", "wp-config.php", "*.pem", "*.key", "id_rsa", "id_ecdsa", "id_ed25519", "*.p12", "*.pfx",
	"*.sqlite", "*.sqlite3", "*.db", "config.php", "database.yml", "settings.py", "credentials", "credentials.json",
	".htpasswd", ".pgpass", ".my.cnf", ".netrc", "*.kdbx",
}

// scanLine lists, as an unprivileged account (nobody), what any user of the
// server can read that looks like a secret: find's -readable checks the
// running user's own access, so the list is what an access user would see
// (threats D4–D6). It changes nothing.
func scanLine() string {
	var names []string
	for _, n := range secretNames {
		names = append(names, "-name "+shellx.Quote(n))
	}
	return `echo --secrets--; runuser -u nobody -- find /var/www /srv /opt /home /etc -xdev -maxdepth 6 ` +
		`\( -path /etc/ssh -o -path /proc \) -prune -o -type f -readable \( ` + strings.Join(names, " -o ") + ` \) -print 2>/dev/null | head -n 200` +
		`; echo --homes--; for h in /home/*; do [ -d "$h" ] && runuser -u nobody -- test -r "$h" -a -x "$h" && echo "$h"; done` +
		`; echo --hidepid--; grep -E '^proc /proc ' /proc/mounts | grep -q hidepid && echo yes` +
		`; echo --acl--; command -v setfacl` +
		`; echo --cronallow--; [ -e /etc/cron.allow ] && echo yes` +
		`; true`
}

// Scan is what an access user could read without being given it.
type Scan struct {
	// Secrets are readable files that look like secrets.
	Secrets []string `json:"secrets"`
	// Homes are other users' home folders readable by anyone.
	Homes []string `json:"homes"`
	// Hidepid is set when /proc hides other users' processes.
	Hidepid bool `json:"hidepid"`
	// ACL is set when setfacl is there, needed to share folders.
	ACL bool `json:"acl"`
}

// ScanServer runs the read-only scan as root (to switch to nobody).
func ScanServer(ctx context.Context, root Runner, serverID string) (Scan, error) {
	res, err := root.Run(ctx, serverID, app, scanLine(), nil)
	if err != nil {
		return Scan{}, err
	}
	if res.Exit != 0 {
		return Scan{}, failure(res)
	}
	return ParseScan(res.Stdout), nil
}

// ParseScan reads scanLine's output.
func ParseScan(out []byte) Scan {
	sec := sections(out)
	sc := Scan{Secrets: []string{}, Homes: []string{}}
	for _, l := range sec["secrets"] {
		if l = strings.TrimSpace(l); l != "" {
			sc.Secrets = append(sc.Secrets, l)
		}
	}
	for _, l := range sec["homes"] {
		if l = strings.TrimSpace(l); l != "" {
			sc.Homes = append(sc.Homes, l)
		}
	}
	sc.Hidepid = first(sec["hidepid"]) == "yes"
	sc.ACL = first(sec["acl"]) != ""
	return sc
}

// createLine makes the access user. The principal file is written last, so
// the account cannot be reached until everything else worked; any failure
// before it removes the account again.
func createLine(u UserSpec, principal string) string {
	n := shellx.Quote(u.Name)
	// groups is every group the new account may have, and no other
	// (threats D3, G3).
	groups := u.Name
	var supp []string
	if u.Journal {
		supp = append(supp, "systemd-journal")
	}
	if u.Group != "" {
		supp = append(supp, u.Group)
	}
	extra := ""
	if len(supp) > 0 {
		groups += " " + strings.Join(supp, " ")
		extra = " -G " + shellx.Quote(strings.Join(supp, ","))
	}
	// undo takes back what a failed create did, ACL entries included.
	acls := ""
	for _, f := range u.Folders {
		q := shellx.Quote(f)
		acls += `setfacl -R -P -x "u:$n" ` + q + ` 2>/dev/null; find ` + q + ` -xdev -type d -exec setfacl -x "d:u:$n" {} + 2>/dev/null; ` + TidyACL(q) + `; `
	}
	var b strings.Builder
	b.WriteString(`set -u
n=` + n + `
undo() { ` + acls + `pkill -KILL -u "$n" 2>/dev/null; sleep 0.2; userdel "$n" 2>/dev/null; rm -r --one-file-system -- "/home/$n" 2>/dev/null; rm -f ` + grants + `/"$n" ` + Principals + `/"$n"; }
[ -f ` + DropIn + ` ] || { echo DAVISH_NOT_SET_UP; exit 3; }
getent passwd "$n" >/dev/null && { echo DAVISH_EXISTS; exit 3; }
[ -L ` + Principals + `/"$n" ] || [ -L ` + grants + ` ] && { echo DAVISH_SYMLINK; exit 3; }
`)
	if u.Group != "" {
		// Only a group Davish set up: it exists and has a grants file.
		gq := shellx.Quote(u.Group)
		b.WriteString(`getent group ` + gq + ` >/dev/null && [ -f ` + grants + `/` + gq + ` ] && [ ! -L ` + grants + `/` + gq + ` ] || { echo DAVISH_NO_GROUP; exit 3; }
`)
	}
	if len(u.Folders) > 0 {
		b.WriteString(`command -v setfacl >/dev/null || { echo DAVISH_NO_ACL; exit 3; }
`)
		for _, f := range u.Folders {
			q := shellx.Quote(f)
			b.WriteString(`[ -d ` + q + ` ] && [ ! -L ` + q + ` ] || { echo "DAVISH_FOLDER"; exit 3; }
`)
		}
	}
	b.WriteString(`useradd --create-home --shell /bin/bash --user-group` + extra + ` "$n" || { echo DAVISH_USERADD; exit 3; }
usermod -p '*' "$n" || { undo; echo DAVISH_USERADD; exit 3; }
[ "$(id -Gn "$n" | tr ' ' '\n' | sort | tr '\n' ' ')" = "$(echo ` + shellx.Quote(groups) + ` | tr ' ' '\n' | sort | tr '\n' ' ')" ] || { undo; echo DAVISH_GROUPS; exit 5; }
`)
	if !u.Expires.IsZero() {
		b.WriteString(`chage -E ` + u.Expires.UTC().Format("2006-01-02") + ` "$n" || { undo; echo DAVISH_EXPIRE; exit 3; }
`)
	}
	b.WriteString(`install -d -o root -g root -m 755 ` + grants + ` || { undo; echo DAVISH_WRITE; exit 3; }
` + writeFile(grants+"/"+u.Name, strings.Join(u.Folders, "\n")+"\n") + ` || { undo; echo DAVISH_WRITE; exit 3; }
`)
	for _, f := range u.Folders {
		q := shellx.Quote(f)
		b.WriteString(`setfacl -R -P -m "u:$n:rX" ` + q + ` && find ` + q + ` -xdev -type d -exec setfacl -m "d:u:$n:rX" {} + || { undo; echo DAVISH_ACL; exit 3; }
`)
	}
	b.WriteString(`[ -e /etc/cron.allow ] || grep -qx "$n" /etc/cron.deny 2>/dev/null || echo "$n" >> /etc/cron.deny
[ -e /etc/at.allow ] || grep -qx "$n" /etc/at.deny 2>/dev/null || echo "$n" >> /etc/at.deny
` + writeFile("/etc/security/limits.d/50-"+u.Name+".conf", u.Name+" hard nproc "+strconv.Itoa(MaxProcs)+"\n") + ` || { undo; echo DAVISH_WRITE; exit 3; }
loginctl disable-linger "$n" 2>/dev/null
` + writeFile(Principals+"/"+u.Name, principal+"\n") + ` || { undo; echo DAVISH_WRITE; exit 3; }
echo DAVISH_CREATED`)
	return b.String()
}

// listLine prints, without changing anything, what removing user takes
// away; removeUserLine removes exactly that, with the same paths (rule 1 of
// INCIDENT-296).
func listLine(name string) string {
	n := shellx.Quote(name)
	return `n=` + n + `
echo --account--; getent passwd "$n" | cut -d: -f1,6
echo --principal--; [ -e ` + Principals + `/"$n" ] && echo ` + Principals + `/"$n"
echo --grants--; [ -f ` + grants + `/"$n" ] && cat ` + grants + `/"$n"
echo --processes--; pgrep -u "$n" -l 2>/dev/null
echo --deny--; grep -lx "$n" /etc/cron.deny /etc/at.deny 2>/dev/null
echo --limits--; [ -e /etc/security/limits.d/50-"$n".conf ] && echo /etc/security/limits.d/50-"$n".conf
echo --home--; [ -d /home/"$n" ] && { diff -rq /etc/skel /home/"$n" >/dev/null 2>&1 && echo plain || echo used; }
true`
}

// Removal is what removing an access user would take away.
type Removal struct {
	Account   bool     `json:"account"`
	Principal bool     `json:"principal"`
	Folders   []string `json:"folders"`
	Processes []string `json:"processes"`
	Deny      []string `json:"deny"`
	Limits    bool     `json:"limits"`
	// Home is "plain" (only what useradd put there: removed), "used" (kept
	// and listed) or "" (none).
	Home string `json:"home"`
}

// ParseRemoval reads listLine's output.
func ParseRemoval(out []byte) Removal {
	sec := sections(out)
	r := Removal{Folders: []string{}, Processes: []string{}, Deny: []string{}}
	r.Account = first(sec["account"]) != ""
	r.Principal = first(sec["principal"]) != ""
	for _, l := range sec["grants"] {
		if l = strings.TrimSpace(l); l != "" {
			r.Folders = append(r.Folders, l)
		}
	}
	for _, l := range sec["processes"] {
		if l = strings.TrimSpace(l); l != "" {
			r.Processes = append(r.Processes, l)
		}
	}
	for _, l := range sec["deny"] {
		if l = strings.TrimSpace(l); l != "" {
			r.Deny = append(r.Deny, l)
		}
	}
	r.Limits = first(sec["limits"]) != ""
	r.Home = first(sec["home"])
	return r
}

// removeUserLine removes an access user: it stops its processes first (a
// certificate only gates logging in, threat D7), takes back the ACL entries
// listed in its grants file and nothing else, and removes the home folder
// only when it holds just what useradd put there.
func removeUserLine(name string) string {
	return `set -u
n=` + shellx.Quote(name) + `
getent passwd "$n" >/dev/null || { echo DAVISH_NO_USER; exit 3; }
rm -f ` + Principals + `/"$n"
pkill -KILL -u "$n" 2>/dev/null
for i in $(seq 50); do pgrep -u "$n" >/dev/null || break; sleep 0.1; done
pgrep -u "$n" >/dev/null && { echo DAVISH_BUSY; exit 5; }
if [ -f ` + grants + `/"$n" ] && command -v setfacl >/dev/null; then
  while IFS= read -r f; do
    [ -n "$f" ] && [ -d "$f" ] && [ ! -L "$f" ] || continue
    setfacl -R -P -x "u:$n" "$f" 2>/dev/null
    find "$f" -xdev -type d -exec setfacl -x "d:u:$n" {} + 2>/dev/null
    ` + TidyACL(`"$f"`) + `
  done < ` + grants + `/"$n"
fi
for f in /etc/cron.deny /etc/at.deny; do [ -f "$f" ] && sed -i "/^$n\$/d" "$f"; done
rm -f /etc/security/limits.d/50-"$n".conf ` + grants + `/"$n"
h=/home/"$n"
plain=no; [ -d "$h" ] && [ ! -L "$h" ] && diff -rq /etc/skel "$h" >/dev/null 2>&1 && plain=yes
userdel "$n" || { echo DAVISH_USERDEL; exit 3; }
if [ "$plain" = yes ]; then rm -r --one-file-system -- "$h"; elif [ -d "$h" ]; then echo "DAVISH_HOME_KEPT $h"; fi
echo DAVISH_REMOVED`
}

// UserPlan is what the confirmation shows for one access user.
type UserPlan struct {
	Create Plan `json:"create"`
	Remove Plan `json:"remove"`
	// List is the read-only command that tells what Remove takes away.
	List Plan `json:"list"`
}

// PlanUser gives the commands for u. root is whether the login is root.
func PlanUser(u UserSpec, root bool) (UserPlan, error) {
	principal, err := u.check()
	if err != nil {
		return UserPlan{}, err
	}
	return UserPlan{
		Create: form(createLine(u, principal), root),
		Remove: form(removeUserLine(u.Name), root),
		List:   form(listLine(u.Name), root),
	}, nil
}

// CreateUser makes u. command must be PlanUser's Create command for u.
func CreateUser(ctx context.Context, root Runner, serverID string, u UserSpec, asRoot bool, command string) error {
	plan, err := PlanUser(u, asRoot)
	if err != nil {
		return err
	}
	if command != plan.Create.Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	principal, _ := u.check()
	res, err := root.Run(ctx, serverID, app, createLine(u, principal), nil)
	if err != nil {
		return err
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_CREATED") {
		return userFailure(res)
	}
	return nil
}

// ListRemoval reads what removing name takes away, changing nothing.
func ListRemoval(ctx context.Context, root Runner, serverID, name string) (Removal, error) {
	if !ValidUser(name) {
		return Removal{}, ErrUser
	}
	res, err := root.Run(ctx, serverID, app, listLine(name), nil)
	if err != nil {
		return Removal{}, err
	}
	return ParseRemoval(res.Stdout), nil
}

// RemoveUser removes name. command must be PlanUser's Remove command. It
// returns the home folder it kept, "" when it removed it or there was none.
func RemoveUser(ctx context.Context, root Runner, serverID, name string, asRoot bool, command string) (string, error) {
	if !ValidUser(name) {
		return "", ErrUser
	}
	if command != form(removeUserLine(name), asRoot).Command {
		return "", apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	res, err := root.Run(ctx, serverID, app, removeUserLine(name), nil)
	if err != nil {
		return "", err
	}
	out := string(res.Stdout)
	if res.Exit != 0 || !strings.Contains(out, "DAVISH_REMOVED") {
		return "", userFailure(res)
	}
	for _, l := range strings.Split(out, "\n") {
		if h, ok := strings.CutPrefix(strings.TrimSpace(l), "DAVISH_HOME_KEPT "); ok {
			return h, nil
		}
	}
	return "", nil
}

func userFailure(res audit.Result) error {
	out := string(res.Stdout) + "\n" + string(res.Stderr)
	switch {
	case strings.Contains(out, "DAVISH_NOT_SET_UP"):
		return apperr.New(apperr.InvalidInput, "set the server up for Davish Access first")
	case strings.Contains(out, "DAVISH_EXISTS"):
		return apperr.New(apperr.InvalidInput, "an account with this name already exists")
	case strings.Contains(out, "DAVISH_NO_ACL"):
		return apperr.New(apperr.CmdMissing, "setfacl is not on this server (package acl), so folders cannot be shared")
	case strings.Contains(out, "DAVISH_FOLDER"):
		return apperr.New(apperr.InvalidInput, "a folder to share does not exist or is a link")
	case strings.Contains(out, "DAVISH_GROUPS"):
		return apperr.New(apperr.CmdFailed, "the new account got groups it must not have, so it was removed again")
	case strings.Contains(out, "DAVISH_BUSY"):
		return apperr.New(apperr.CmdFailed, "the account's processes would not stop, so it was not removed")
	case strings.Contains(out, "DAVISH_NOT_TRUSTED"):
		return apperr.New(apperr.InvalidInput, "this server no longer trusts the key that signed the certificate")
	case strings.Contains(out, "DAVISH_NO_USER"):
		return apperr.New(apperr.InvalidInput, "there is no such account")
	case strings.Contains(out, "DAVISH_NO_GROUP"):
		return apperr.New(apperr.InvalidInput, "there is no such access group on this server; set it up first")
	case strings.Contains(out, "DAVISH_NOT_OURS"):
		return apperr.New(apperr.InvalidInput, "this group was not set up by Davish, so it is left alone")
	case strings.Contains(out, "DAVISH_MEMBERS"):
		return apperr.New(apperr.InvalidInput, "the group still has members; remove them first")
	}
	return failure(res)
}
