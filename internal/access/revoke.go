package access

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// revokeLine adds serials of certificates signed by ca to the server's KRL
// and stops user's processes, since a certificate only gates logging in
// (spec 3.5, threats A6, D7). A serial in a KRL belongs to one CA, and
// ssh-keygen -s reads only the first key of a file, so the signing CA is
// written on its own: ca.pub may list several devices' CAs.
func revokeLine(user string, serials []uint64, ca string) string {
	return `set -u
[ -f ` + KRLFile + ` ] && [ ! -L ` + KRLFile + ` ] || { echo DAVISH_NOT_SET_UP; exit 3; }
grep -qxF ` + shellx.Quote(ca) + ` ` + CAFile + ` || { echo DAVISH_NOT_TRUSTED; exit 3; }
t=$(mktemp ` + Dir + `/.revoke.XXXXXX) || exit 3
c=$(mktemp ` + Dir + `/.revoke-ca.XXXXXX) || { rm -f "$t"; exit 3; }
printf '%s' ` + shellx.Quote(RevocationSpec(serials)) + ` > "$t"
printf '%s\n' ` + shellx.Quote(ca) + ` > "$c"
ssh-keygen -q -k -u -s "$c" -f ` + KRLFile + ` "$t"; r=$?
rm -f "$t" "$c"
[ $r -eq 0 ] || { echo DAVISH_KRL; exit 3; }
chmod 644 ` + KRLFile + `
pkill -KILL -u ` + shellx.Quote(user) + ` 2>/dev/null
echo DAVISH_REVOKED`
}

// PlanRevoke gives the command that revokes serials of user's certificates
// signed by ca (an authorized_keys line).
func PlanRevoke(user string, serials []uint64, ca string, root bool) (Plan, error) {
	if !ValidUser(user) {
		return Plan{}, ErrUser
	}
	if RevocationSpec(serials) == "" {
		return Plan{}, apperr.New(apperr.InvalidInput, "no certificate to revoke")
	}
	if k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(ca)); err != nil || k.Type() != ssh.KeyAlgoED25519 {
		return Plan{}, apperr.New(apperr.InvalidInput, "not a CA key")
	}
	return form(revokeLine(user, serials, ca), root), nil
}

// Revoke runs PlanRevoke's command; command must be what it gave.
func Revoke(ctx context.Context, root Runner, serverID, user string, serials []uint64, ca string, asRoot bool, command string) error {
	p, err := PlanRevoke(user, serials, ca, asRoot)
	if err != nil {
		return err
	}
	if command != p.Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	res, err := root.Run(ctx, serverID, app, revokeLine(user, serials, ca), nil)
	if err != nil {
		return err
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_REVOKED") {
		return userFailure(res)
	}
	return nil
}

// Login is one certificate login sshd logged (spec 6).
type Login struct {
	Time   string `json:"time"`
	User   string `json:"user"`
	From   string `json:"from"`
	KeyID  string `json:"keyId"`
	Serial uint64 `json:"serial,string"`
}

// loginsLine reads the last week of accepted certificate logins for access
// users from the journal, or the auth log where there is no journal.
const loginsLine = `{ journalctl -u ssh -u sshd --since "-7 days" -o short-iso --no-pager -q 2>/dev/null || cat /var/log/auth.log 2>/dev/null; } | grep -F 'Accepted publickey for davish-' | grep -F 'CERT' | tail -n 500; true`

// sshd writes: Accepted publickey for USER from ADDR port N ssh2:
// ED25519-CERT SHA256:... ID davish:SHA256:...:REQ (serial N) CA ED25519 SHA256:...
var loginRe = regexp.MustCompile(`^(\S+) .*Accepted publickey for (davish-[a-z0-9-]+) from (\S+) port \d+ ssh2: \S+-CERT \S+ ID (\S+) \(serial (\d+)\) CA `)

// ParseLogins reads loginsLine's output, newest first.
func ParseLogins(out []byte) []Login {
	var ls []Login
	for _, l := range strings.Split(string(out), "\n") {
		m := loginRe.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		n, err := strconv.ParseUint(m[5], 10, 64)
		if err != nil {
			continue
		}
		ls = append(ls, Login{Time: m[1], User: m[2], From: m[3], KeyID: m[4], Serial: n})
	}
	for i, j := 0, len(ls)-1; i < j; i, j = i+1, j-1 {
		ls[i], ls[j] = ls[j], ls[i]
	}
	return ls
}

// Logins reads the certificate logins of the last week, as root.
func Logins(ctx context.Context, root Runner, serverID string) ([]Login, error) {
	res, err := root.Run(ctx, serverID, app, loginsLine, nil)
	if err != nil {
		return nil, err
	}
	return ParseLogins(res.Stdout), nil
}

// ParseSerials reads certificate serials sent as decimal strings (a 64-bit
// serial does not fit JavaScript's numbers).
func ParseSerials(in []string) ([]uint64, error) {
	out := make([]uint64, 0, len(in))
	for _, s := range in {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return nil, apperr.New(apperr.InvalidInput, "not a certificate serial")
		}
		out = append(out, n)
	}
	return out, nil
}
