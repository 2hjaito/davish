package access

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// Setting a server up for Davish Access (docs/access-spec.md 3.1, 3.2):
// one drop-in for sshd and a few root-owned files. Nothing the owner wrote is
// edited. The change is checked by sshd -t, a reload keeps open sessions, a
// fresh login with the owner's key must still work afterwards or the change
// is undone over the open session, and a timer on the server undoes it on
// its own after RollbackAfter if Davish never confirms (threat C1).

const app = "access"

// Paths of spec 3.1.
const (
	Dir        = "/etc/ssh/davish"
	CAFile     = Dir + "/ca.pub"
	Principals = Dir + "/principals"
	KRLFile    = Dir + "/revoked.krl"
	DropIn     = "/etc/ssh/sshd_config.d/50-davish-access.conf"
	// pending marks a change not confirmed yet; the rollback timer undoes
	// the change while it exists.
	pending = "/run/davish-access.pending"
)

// RollbackAfter is how long the server waits for Davish to confirm a change
// before undoing it. Tests shorten it.
var RollbackAfter = 120 * time.Second

// The reasons a server is not offered the setup.
const (
	BlockNoInclude  = "noInclude"   // sshd_config does not read sshd_config.d
	BlockOldSSH     = "oldSSH"      // OpenSSH older than 8.2
	BlockCAExists   = "caExists"    // sshd already trusts a user CA, principals file or KRL of its own (C3)
	BlockGroups     = "allowGroups" // AllowGroups limits logins; draft 1 does not add a group
	BlockDenied     = "denied"      // DenyUsers or DenyGroups could match davish-* users
	BlockUsers      = "users"       // accounts named davish-* exist that Davish did not set up (C7)
	BlockSymlink    = "symlink"     // a path Davish would write is a symbolic link (C5)
	BlockNoKRLTools = "noKeygen"    // ssh-keygen is missing, so no revocation list can be made
)

// Status is what the server does now, read as root without changing it.
type Status struct {
	// Ours is set when Davish's drop-in is there.
	Ours bool `json:"ours"`
	// AllowUsers is set when sshd limits logins with AllowUsers, so the
	// drop-in must allow davish-* too.
	AllowUsers bool `json:"allowUsers"`
	// Version is OpenSSH's, as "9.6", "" when unknown.
	Version string `json:"version"`
	// Users are the accounts named davish-*.
	Users []string `json:"users"`
	// BadModes lists Davish's files whose owner or mode is not root's
	// 0755/0644 (threat C4), as "path owner mode".
	BadModes []string `json:"badModes"`
	// Skew is the server clock minus this device's, in seconds.
	Skew int64 `json:"skew"`
	// CAs are the CA lines the server trusts now (Davish's ca.pub): other
	// devices of the owner keep theirs when this one is added.
	CAs []string `json:"cas"`
	// Blocked lists why the setup is not offered, as the Block* codes.
	Blocked []string `json:"blocked"`
	// Groups are the access groups Davish set up here (ADR 0054).
	Groups []GroupState `json:"groups"`
}

// GroupState is an access group as the server has it: its members and the
// folders in its grants file.
type GroupState struct {
	Name    string   `json:"name"`
	Members []string `json:"members"`
	Folders []string `json:"folders"`
}

// includeCheck succeeds when sshd_config reads sshd_config.d.
const includeCheck = `[ -d /etc/ssh/sshd_config.d ] && grep -qiE "^[[:space:]]*include[[:space:]].*sshd_config\.d" /etc/ssh/sshd_config`

const reload = `{ systemctl reload ssh 2>/dev/null || systemctl reload sshd 2>/dev/null; }`

// statusLine reads what Status needs, as root, changing nothing.
const statusLine = `echo --eff--; sshd -T 2>/dev/null | grep -iE "^(trustedusercakeys|authorizedprincipalsfile|revokedkeys|allowusers|allowgroups|denyusers|denygroups) "` +
	`; echo --include--; ` + includeCheck + ` && echo yes` +
	`; echo --ours--; [ -e ` + DropIn + ` ] && echo yes` +
	`; echo --version--; ssh -V 2>&1` +
	`; echo --users--; getent passwd | cut -d: -f1 | grep '^davish-'` +
	`; echo --links--; for p in ` + Dir + ` ` + CAFile + ` ` + Principals + ` ` + KRLFile + ` ` + DropIn + `; do [ -L "$p" ] && echo "$p"; done` +
	`; echo --modes--; [ -d ` + Dir + ` ] && find ` + Dir + ` -maxdepth 2 \( -type d -o -type f \) -printf '%p %u %m\n'` +
	`; echo --keygen--; command -v ssh-keygen` +
	`; echo --clock--; date +%s` +
	`; echo --ca--; [ -f ` + CAFile + ` ] && [ ! -L ` + CAFile + ` ] && cat ` + CAFile +
	`; echo --groups--; for g in $(getent group | cut -d: -f1 | grep '^davish-g-'); do [ -f ` + grants + `/"$g" ] && [ ! -L ` + grants + `/"$g" ] || continue;` +
	` printf 'G\t%s\t%s\n' "$g" "$(getent group "$g" | cut -d: -f4)";` +
	` while IFS= read -r f; do [ -n "$f" ] && printf 'F\t%s\t%s\n' "$g" "$f"; done < ` + grants + `/"$g"; done` +
	`; true`

var opensshVersion = regexp.MustCompile(`OpenSSH_(\d+)\.(\d+)`)

// ReadStatus reads the server's state through root (sudo.Keeper, or the
// plain runner when the login is root).
func ReadStatus(ctx context.Context, root Runner, serverID string, now time.Time) (Status, error) {
	res, err := root.Run(ctx, serverID, app, statusLine, nil)
	if err != nil {
		return Status{}, err
	}
	if res.Exit != 0 {
		return Status{}, failure(res)
	}
	return ParseStatus(res.Stdout, now), nil
}

// ParseStatus reads statusLine's output; now is this device's clock when it
// ran.
func ParseStatus(out []byte, now time.Time) Status {
	sec := sections(out)
	st := Status{Users: []string{}, BadModes: []string{}, Blocked: []string{}, CAs: []string{}, Groups: parseGroups(sec["groups"])}
	st.Ours = first(sec["ours"]) == "yes"
	block := func(code string) {
		for _, c := range st.Blocked {
			if c == code {
				return
			}
		}
		st.Blocked = append(st.Blocked, code)
	}
	if first(sec["include"]) != "yes" {
		block(BlockNoInclude)
	}
	if m := opensshVersion.FindStringSubmatch(strings.Join(sec["version"], " ")); m != nil {
		st.Version = m[1] + "." + m[2]
		major, _ := strconv.Atoi(m[1])
		minor, _ := strconv.Atoi(m[2])
		if major < 8 || major == 8 && minor < 2 {
			block(BlockOldSSH)
		}
	} else {
		block(BlockOldSSH)
	}
	for _, l := range sec["eff"] {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		key, val := strings.ToLower(f[0]), f[1:]
		switch key {
		case "trustedusercakeys", "authorizedprincipalsfile", "revokedkeys":
			if strings.EqualFold(val[0], "none") {
				continue
			}
			if !st.Ours || !ourValue(key, val[0]) {
				block(BlockCAExists)
			}
		case "allowusers":
			// sshd -T prints one line per pattern; Davish's own adds one.
			if !st.Ours || val[0] != UserPrefix+"*" {
				st.AllowUsers = true
			}
		case "allowgroups":
			block(BlockGroups)
		case "denyusers", "denygroups":
			for _, p := range val {
				if denies(key, p) {
					block(BlockDenied)
				}
			}
		}
	}
	for _, u := range sec["users"] {
		u = strings.TrimSpace(u)
		if u != "" {
			st.Users = append(st.Users, u)
		}
	}
	if len(st.Users) > 0 && !st.Ours {
		block(BlockUsers)
	}
	if len(sec["links"]) > 0 {
		block(BlockSymlink)
	}
	for _, l := range sec["modes"] {
		f := strings.Fields(l)
		if len(f) != 3 {
			continue
		}
		want := "644"
		if f[0] == Dir || f[0] == Principals {
			want = "755"
		}
		if f[1] != "root" || f[2] != want {
			st.BadModes = append(st.BadModes, l)
		}
	}
	if first(sec["keygen"]) == "" {
		block(BlockNoKRLTools)
	}
	for _, l := range sec["ca"] {
		if k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(l)); err == nil && k.Type() == ssh.KeyAlgoED25519 {
			st.CAs = append(st.CAs, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))))
		}
	}
	if n, err := strconv.ParseInt(first(sec["clock"]), 10, 64); err == nil {
		st.Skew = n - now.Unix()
	}
	return st
}

// ourValue tells whether sshd's value is the one Davish's drop-in sets.
func ourValue(key, v string) bool {
	switch key {
	case "trustedusercakeys":
		return v == CAFile
	case "authorizedprincipalsfile":
		return v == Principals+"/%u"
	case "revokedkeys":
		return v == KRLFile
	}
	return false
}

// denies tells whether a DenyUsers or DenyGroups pattern could match an
// access user (or its group, named as the user). A user@host pattern is read
// by its user part; a pattern this cannot read counts as matching.
func denies(key, pattern string) bool {
	p := pattern
	if key == "denyusers" {
		if i := strings.IndexByte(p, '@'); i >= 0 {
			p = p[:i]
		}
	}
	p = strings.TrimPrefix(p, "!")
	ok, err := path.Match(p, UserPrefix+"x")
	return err != nil || ok
}

// Plan is a command in the two forms the app offers: run by Davish once
// confirmed, or typed into Terminal where sudo asks for its password.
type Plan struct {
	Command  string `json:"command"`
	Terminal string `json:"terminal"`
}

// SetupPlan is what the confirmation shows: the setup and its undo.
type SetupPlan struct {
	Setup  Plan `json:"setup"`
	Remove Plan `json:"remove"`
	// DropIn is the file's text, for the dialog to show on its own.
	DropIn string `json:"dropIn"`
}

// dropInText is the drop-in of spec 3.1; allowUsers adds the AllowUsers line
// that a server limiting logins needs (sshd adds AllowUsers lines together,
// so on a server without AllowUsers the line is left out: there it would
// shut out everyone else).
func dropInText(allowUsers bool) string {
	var b strings.Builder
	b.WriteString("# Davish Access (docs/access-spec.md). Remove it from Davish, or delete this file and reload sshd.\n")
	b.WriteString("TrustedUserCAKeys " + CAFile + "\n")
	b.WriteString("AuthorizedPrincipalsFile " + Principals + "/%u\n")
	b.WriteString("RevokedKeys " + KRLFile + "\n")
	if allowUsers {
		b.WriteString("AllowUsers " + UserPrefix + "*\n")
	}
	b.WriteString("\nMatch User " + UserPrefix + "*\n")
	for _, l := range []string{
		"AuthorizedKeysFile none",
		"PasswordAuthentication no",
		"KbdInteractiveAuthentication no",
		"AllowTcpForwarding no",
		"AllowAgentForwarding no",
		"AllowStreamLocalForwarding no",
		"X11Forwarding no",
		"PermitTunnel no",
		"PermitUserRC no",
	} {
		b.WriteString("    " + l + "\n")
	}
	return b.String()
}

// caLines is ca.pub: one authorized_keys line per CA, comments dropped.
func caLines(cas []ssh.PublicKey) (string, error) {
	if len(cas) == 0 {
		return "", apperr.New(apperr.InvalidInput, "no CA key to trust")
	}
	var b strings.Builder
	for _, k := range cas {
		if k == nil || k.Type() != ssh.KeyAlgoED25519 {
			return "", apperr.New(apperr.InvalidInput, "a CA key is not Ed25519")
		}
		b.Write(ssh.MarshalAuthorizedKey(k))
	}
	return b.String(), nil
}

// writeFile writes text to dst as root 0644 through a temporary file in the
// same root-owned directory and a rename, which replaces a link instead of
// following it (threat C5).
func writeFile(dst, text string) string {
	return `t=$(mktemp ` + path.Dir(dst) + `/.davish.XXXXXX) && printf '%s' ` + shellx.Quote(text) +
		` > "$t" && chmod 644 "$t" && chown root:root "$t" && mv -f "$t" ` + dst
}

// setupLine is the setup script. It prints a DAVISH_ marker and exits with
// a number when it stopped or undid itself.
func setupLine(cas string, allowUsers bool) string {
	return `set -u
` + includeCheck + ` || { echo DAVISH_NO_INCLUDE; exit 3; }
for p in ` + Dir + ` ` + CAFile + ` ` + Principals + ` ` + KRLFile + ` ` + DropIn + `; do [ -L "$p" ] && { echo DAVISH_SYMLINK; exit 3; }; done
install -d -o root -g root -m 755 ` + Dir + ` ` + Principals + ` || { echo DAVISH_DIR; exit 3; }
` + writeFile(CAFile, cas) + ` || { echo DAVISH_WRITE; exit 3; }
[ -e ` + KRLFile + ` ] || { ssh-keygen -q -k -f ` + KRLFile + ` && chmod 644 ` + KRLFile + `; } || { echo DAVISH_KRL; exit 3; }
[ -r ` + KRLFile + ` ] || { echo DAVISH_KRL; exit 3; }
` + writeFile(DropIn, dropInText(allowUsers)) + ` || { echo DAVISH_WRITE; exit 3; }
sshd -t || { rm -f ` + DropIn + `; echo DAVISH_SSHD_T; exit 4; }
touch ` + pending + `
( setsid sh -c 'sleep ` + strconv.Itoa(int(RollbackAfter/time.Second)) + `; if [ -e ` + pending + ` ]; then rm -f ` + DropIn + ` ` + pending + `; ` + strings.ReplaceAll(reload, `'`, ``) + `; fi' >/dev/null 2>&1 < /dev/null & )
` + reload + ` || { rm -f ` + DropIn + ` ` + pending + `; echo DAVISH_RELOAD; exit 6; }
echo DAVISH_PENDING`
}

// confirmLine cancels the rollback timer once the owner's key logged in.
const confirmLine = `rm -f ` + pending

// removeLine undoes the setup: the drop-in first (so sshd never points at a
// missing KRL, threat C2), then the files Davish wrote, the directories only
// when nothing else is in them (threat D12). Access users are removed on
// their own (spec 3.5) and must be gone first.
const removeLine = `set -u
for u in $(getent passwd | cut -d: -f1 | grep '^davish-'); do echo "DAVISH_USERS $u"; exit 3; done
rm -f ` + DropIn + ` ` + pending + `
sshd -t && ` + reload + ` || { echo DAVISH_RELOAD; exit 6; }
rm -f ` + CAFile + ` ` + KRLFile + `
rmdir ` + Principals + ` ` + grants + ` 2>/dev/null; rmdir ` + Dir + ` 2>/dev/null
true`

// PlanSetup gives the commands for trusting cas on a server in state st.
// root is whether the login is root (no sudo).
func PlanSetup(cas []ssh.PublicKey, st Status, root bool) (SetupPlan, error) {
	lines, err := caLines(cas)
	if err != nil {
		return SetupPlan{}, err
	}
	return SetupPlan{
		Setup:  form(setupLine(lines, st.AllowUsers), root),
		Remove: form(removeLine, root),
		DropIn: dropInText(st.AllowUsers),
	}, nil
}

func form(line string, root bool) Plan {
	if root {
		return Plan{Command: "sh -c " + shellx.Quote(line), Terminal: "sh -c " + shellx.Quote(line)}
	}
	return Plan{Command: "sudo -n sh -c " + shellx.Quote(line), Terminal: "sudo sh -c " + shellx.Quote(line)}
}

// Runner runs a line as root on a server and records it in the audit log:
// sudo.Keeper, or a plain runner when the login is root.
type Runner interface {
	Run(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error)
}

// KeyChecker logs in to a server over a fresh connection with its key only
// (conn.Manager.CheckKeyLogin).
type KeyChecker interface {
	CheckKeyLogin(ctx context.Context, serverID string) error
}

// After a reload sshd refuses connections for a moment; the key is tried a
// few times before it counts as locked out.
var (
	afterReloadTries = 6
	afterReloadWait  = 500 * time.Millisecond
)

// Setup trusts cas on the server. command must be the Setup command
// PlanSetup gives for the server's current state: the state is read again,
// and a command that no longer matches is refused rather than run.
func Setup(ctx context.Context, root Runner, keys KeyChecker, serverID string, cas []ssh.PublicKey, asRoot bool, command string, now time.Time) error {
	st, err := ReadStatus(ctx, root, serverID, now)
	if err != nil {
		return err
	}
	if len(st.Blocked) > 0 {
		return apperr.New(apperr.InvalidInput, "this server cannot be set up: "+strings.Join(st.Blocked, ", "))
	}
	plan, err := PlanSetup(cas, st, asRoot)
	if err != nil {
		return err
	}
	if command != plan.Setup.Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	if err := keys.CheckKeyLogin(ctx, serverID); err != nil {
		return apperr.Wrap(apperr.SecKeyLoginFailed, "your key could not log in before the change, so nothing was changed", err)
	}
	line := setupLine(mustLines(cas), st.AllowUsers)
	res, err := root.Run(ctx, serverID, app, line, nil)
	if err != nil {
		return err
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_PENDING") {
		return failure(res)
	}
	if err := keyAfterReload(ctx, keys, serverID); err != nil {
		if _, uerr := root.Run(ctx, serverID, app, undoLine, nil); uerr != nil {
			return apperr.Wrap(apperr.SecKeyLoginLost, fmt.Sprintf("your key could not log in after the change; the server undoes it by itself within %d seconds", int(RollbackAfter/time.Second)), err)
		}
		return apperr.Wrap(apperr.SecKeyLoginLost, "your key could not log in after the change, so it was undone", err)
	}
	if res, err := root.Run(ctx, serverID, app, confirmLine, nil); err != nil || res.Exit != 0 {
		// The timer will undo a working setup: say so rather than claim it.
		return apperr.New(apperr.CmdFailed, fmt.Sprintf("the setup works, but confirming it failed, so the server undoes it within %d seconds", int(RollbackAfter/time.Second)))
	}
	return nil
}

// undoLine takes the drop-in away again over the open session.
const undoLine = `rm -f ` + DropIn + ` ` + pending + `; ` + reload

func mustLines(cas []ssh.PublicKey) string {
	l, _ := caLines(cas)
	return l
}

// Remove undoes the setup. command must be PlanSetup's Remove command.
func Remove(ctx context.Context, root Runner, serverID string, asRoot bool, command string) error {
	if command != form(removeLine, asRoot).Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	res, err := root.Run(ctx, serverID, app, removeLine, nil)
	if err != nil {
		return err
	}
	if res.Exit != 0 {
		return failure(res)
	}
	return nil
}

func keyAfterReload(ctx context.Context, keys KeyChecker, serverID string) error {
	var err error
	for i := 0; i < afterReloadTries; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(afterReloadWait):
			}
		}
		if err = keys.CheckKeyLogin(ctx, serverID); err == nil {
			return nil
		}
	}
	return err
}

// failure turns what a failed script printed into an error.
func failure(res audit.Result) error {
	out := strings.TrimSpace(string(res.Stderr) + "\n" + string(res.Stdout))
	switch {
	case strings.Contains(out, "password is required") || strings.Contains(out, "need to be root") ||
		strings.Contains(out, "ermission denied"):
		return apperr.New(apperr.CmdNeedsRoot, "sudo needs a password on this server")
	case strings.Contains(out, "DAVISH_NO_INCLUDE"):
		return apperr.New(apperr.CmdFailed, "sshd does not read /etc/ssh/sshd_config.d here, so nothing was changed")
	case strings.Contains(out, "DAVISH_SYMLINK"):
		return apperr.New(apperr.CmdFailed, "a path Davish would write is a symbolic link, so nothing was changed")
	case strings.Contains(out, "DAVISH_DIR"), strings.Contains(out, "DAVISH_WRITE"), strings.Contains(out, "DAVISH_KRL"):
		return apperr.New(apperr.CmdFailed, "a file could not be written, so sshd was not changed")
	case strings.Contains(out, "DAVISH_SSHD_T"):
		return apperr.New(apperr.CmdFailed, "sshd rejected the new setting, so nothing was changed")
	case strings.Contains(out, "DAVISH_RELOAD"):
		return apperr.New(apperr.CmdFailed, "sshd could not be reloaded, so the change was undone")
	case strings.Contains(out, "DAVISH_USERS"):
		return apperr.New(apperr.InvalidInput, "remove the access users first")
	}
	if res.Exit == 127 || strings.Contains(out, "not found") {
		return apperr.New(apperr.CmdMissing, "sshd or ssh-keygen is not on this server")
	}
	return apperr.New(apperr.CmdFailed, "the command failed")
}

// sections splits output at --name-- lines.
func sections(out []byte) map[string][]string {
	m := map[string][]string{}
	cur := ""
	for _, line := range strings.Split(string(out), "\n") {
		t := strings.TrimSpace(line)
		if len(t) > 4 && strings.HasPrefix(t, "--") && strings.HasSuffix(t, "--") && !strings.Contains(t, " ") {
			cur = strings.Trim(t, "-")
			continue
		}
		if t != "" {
			m[cur] = append(m[cur], line)
		}
	}
	return m
}

func first(l []string) string {
	if len(l) == 0 {
		return ""
	}
	return strings.TrimSpace(l[0])
}

// parseGroups reads the groups section: "G<tab>group<tab>members" lines,
// each followed by "F<tab>group<tab>folder" lines.
func parseGroups(lines []string) []GroupState {
	gs := []GroupState{}
	for _, l := range lines {
		f := strings.SplitN(strings.TrimRight(l, "\r"), "\t", 3)
		if len(f) != 3 || !ValidGroup(f[1]) {
			continue
		}
		switch f[0] {
		case "G":
			g := GroupState{Name: f[1], Members: []string{}, Folders: []string{}}
			for _, m := range strings.Split(f[2], ",") {
				if m = strings.TrimSpace(m); m != "" {
					g.Members = append(g.Members, m)
				}
			}
			gs = append(gs, g)
		case "F":
			if n := len(gs); n > 0 && gs[n-1].Name == f[1] && f[2] != "" {
				gs[n-1].Folders = append(gs[n-1].Folders, f[2])
			}
		}
	}
	return gs
}
