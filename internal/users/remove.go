package users

import (
	"context"
	"strconv"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Removal is what removing an account takes away or leaves, read before the
// confirmation with the same selectors the removal uses (INCIDENT-296).
type Removal struct {
	Name string `json:"name"`
	Home string `json:"home"`
	// HomeFiles and HomeBytes are what the home folder holds; HomeFiles is
	// -1 when there is no home folder Davish would remove (missing, a link,
	// not the account's own).
	HomeFiles int   `json:"homeFiles"`
	HomeBytes int64 `json:"homeBytes"`
	// Processes are the account's running processes, "pid name".
	Processes []string `json:"processes"`
	// Crontab is whether it has a crontab.
	Crontab bool `json:"crontab"`
	// Grants is what Davish gave it and takes back first.
	Grants Grants `json:"grants"`
	// Elsewhere counts the account's files outside its home, up to 20
	// (More when there are more or the count stopped): they stay, owned by
	// a number with no account.
	Elsewhere []string `json:"elsewhere"`
	More      bool     `json:"more"`
	// Davish is an account Davish made.
	Davish bool `json:"davish"`
}

// removalReadLine prints what removing name touches. The home is the one
// getent gives, removed only when it is a folder (not a link) owned by the
// account; removeLine checks the same.
func removalReadLine(name string) string {
	return `set -u
n=` + shellx.Quote(name) + `
e=$(getent passwd "$n") || { echo DAVISH_NO_USER; exit 3; }
uid=$(printf '%s' "$e" | cut -d: -f3); h=$(printf '%s' "$e" | cut -d: -f6)
min=$(awk '$1=="UID_MIN"{print $2}' /etc/login.defs 2>/dev/null); min=${min:-1000}
[ "$uid" -ge "$min" ] || { echo DAVISH_SYSTEM; exit 3; }
echo "H	$h"
if [ -d "$h" ] && [ ! -L "$h" ] && [ "$(stat -c %u "$h")" = "$uid" ]; then
  echo "F	$(find "$h" -xdev | wc -l)	$(du -sbx "$h" 2>/dev/null | cut -f1)"
else echo "F	-1	0"; fi
pgrep -u "$n" -l 2>/dev/null | sed 's/^/P	/'
crontab -l -u "$n" >/dev/null 2>&1 && echo "C	yes"
id -Gn "$n" | tr ' ' '\n' | grep -qx ` + Mark + ` && echo "D	yes"
timeout 15 find / -xdev -user "$n" ! -path "$h" ! -path "$h/*" 2>/dev/null | head -n 21 | sed 's/^/O	/'
echo DAVISH_READ`
}

// ReadRemoval tells what removing name takes away, changing nothing.
func (s *Service) ReadRemoval(ctx context.Context, serverID, name string) (Removal, error) {
	if !userName.MatchString(name) {
		return Removal{}, apperr.New(apperr.InvalidInput, "not an account name")
	}
	res, err := s.root.Run(ctx, serverID, app, removalReadLine(name), nil)
	if err != nil {
		return Removal{}, err
	}
	out := string(res.Stdout)
	switch {
	case strings.Contains(out, "DAVISH_NO_USER"):
		return Removal{}, apperr.New(apperr.InvalidInput, "there is no such account")
	case strings.Contains(out, "DAVISH_SYSTEM"):
		return Removal{}, apperr.New(apperr.InvalidInput, "this is a system account; Davish does not remove it")
	case res.Exit != 0 || !strings.Contains(out, "DAVISH_READ"):
		return Removal{}, apperr.New(apperr.Internal, "what removing the account takes away could not be read")
	}
	r := ParseRemoval(res.Stdout)
	r.Name = name
	cur, err := s.ReadGrants(ctx, serverID, name)
	if err != nil {
		return Removal{}, err
	}
	r.Grants = cur.Grants
	return r, nil
}

// ParseRemoval reads removalReadLine's output.
func ParseRemoval(out []byte) Removal {
	r := Removal{Processes: []string{}, Elsewhere: []string{}, HomeFiles: -1}
	for _, l := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(l, "\t")
		if !ok {
			continue
		}
		switch k {
		case "H":
			r.Home = v
		case "F":
			f, b, _ := strings.Cut(v, "\t")
			r.HomeFiles, _ = strconv.Atoi(f)
			r.HomeBytes, _ = strconv.ParseInt(strings.TrimSpace(b), 10, 64)
		case "P":
			r.Processes = append(r.Processes, v)
		case "C":
			r.Crontab = true
		case "D":
			r.Davish = true
		case "O":
			if len(r.Elsewhere) == 20 {
				r.More = true
				continue
			}
			r.Elsewhere = append(r.Elsewhere, v)
		}
	}
	return r
}

// removeLine takes back what Davish granted (applyLine to nothing), stops
// the account's processes, removes its crontab and the account, and the
// home only when asked and only the folder getent names, if it is the
// account's own and not a link. The group with the account's name goes with
// it (userdel), Davish's mark group stays.
func removeLine(name string, cur Current, dropHome bool) string {
	var b strings.Builder
	b.WriteString(`set -u
n=` + shellx.Quote(name) + `
e=$(getent passwd "$n") || { echo DAVISH_NO_USER; exit 3; }
uid=$(printf '%s' "$e" | cut -d: -f3); h=$(printf '%s' "$e" | cut -d: -f6)
min=$(awk '$1=="UID_MIN"{print $2}' /etc/login.defs 2>/dev/null); min=${min:-1000}
[ "$uid" -ge "$min" ] || { echo DAVISH_SYSTEM; exit 3; }
[ "$n" = "${SUDO_USER:-}" ] && { echo DAVISH_SELF; exit 3; }
`)
	// The crontab first: taking the rights back puts the account in
	// cron.deny, after which crontab -r -u refuses it.
	b.WriteString(`crontab -r -u "$n" 2>/dev/null
`)
	// Rights, in a subshell so its exit does not end this script.
	b.WriteString(`( ` + strings.TrimSuffix(applyLine(name, cur, Grants{}), "echo DAVISH_APPLIED") + ` ) || { echo DAVISH_GRANTS; exit 3; }
rm -f ` + Record + `/"$n"
pkill -KILL -u "$n" 2>/dev/null; for i in $(seq 50); do pgrep -u "$n" >/dev/null || break; sleep 0.1; done
pgrep -u "$n" >/dev/null && { echo DAVISH_BUSY; exit 4; }
sed -i "/^$n\$/d" /etc/cron.allow /etc/cron.deny 2>/dev/null
userdel "$n" || { echo DAVISH_USERDEL; exit 4; }
`)
	if dropHome {
		b.WriteString(`if [ -d "$h" ] && [ ! -L "$h" ] && [ "$(stat -c %u "$h")" = "$uid" ] && [ "$h" != / ]; then rm -r --one-file-system -- "$h" || { echo DAVISH_HOME; exit 4; }; fi
`)
	} else {
		b.WriteString(`[ -d "$h" ] && echo "DAVISH_HOME_KEPT $h"
`)
	}
	b.WriteString(`echo DAVISH_REMOVED`)
	return b.String()
}

// PlanRemove gives the command that removes name.
func (s *Service) PlanRemove(ctx context.Context, serverID, name string, dropHome bool) (Plan, error) {
	if !userName.MatchString(name) {
		return Plan{}, apperr.New(apperr.InvalidInput, "not an account name")
	}
	cur, err := s.ReadGrants(ctx, serverID, name)
	if err != nil {
		return Plan{}, err
	}
	if cur.Foreign {
		return Plan{}, apperr.New(apperr.InvalidInput, Sudoers(name)+" holds lines Davish did not write; remove them by hand first")
	}
	return form(removeLine(name, cur, dropHome), s.asRoot(ctx, serverID)), nil
}

// Remove runs the confirmed removal. It returns the home folder it kept, ""
// when it removed it or there was none.
func (s *Service) Remove(ctx context.Context, serverID, name string, dropHome bool, command string) (string, error) {
	if !userName.MatchString(name) {
		return "", apperr.New(apperr.InvalidInput, "not an account name")
	}
	cur, err := s.ReadGrants(ctx, serverID, name)
	if err != nil {
		return "", err
	}
	line := removeLine(name, cur, dropHome)
	if cur.Foreign || form(line, s.asRoot(ctx, serverID)).Command != command {
		return "", apperr.New(apperr.FSStale, "the account changed since the command was confirmed")
	}
	res, err := s.root.Run(ctx, serverID, app, line, nil)
	if err != nil {
		return "", err
	}
	out := string(res.Stdout)
	if res.Exit == 0 && strings.Contains(out, "DAVISH_REMOVED") {
		for _, l := range strings.Split(out, "\n") {
			if h, ok := strings.CutPrefix(strings.TrimSpace(l), "DAVISH_HOME_KEPT "); ok {
				return h, nil
			}
		}
		return "", nil
	}
	switch {
	case strings.Contains(out, "DAVISH_SELF"):
		return "", apperr.New(apperr.InvalidInput, "this is the account Davish logs in with; nothing was changed")
	case strings.Contains(out, "DAVISH_SYSTEM"):
		return "", apperr.New(apperr.InvalidInput, "this is a system account; nothing was changed")
	case strings.Contains(out, "DAVISH_GRANTS"):
		return "", apperr.New(apperr.Internal, "the account's rights could not be taken back, so it was not removed")
	case strings.Contains(out, "DAVISH_BUSY"):
		return "", apperr.New(apperr.Internal, "the account's processes did not stop; its rights are taken back but the account is still there")
	}
	return "", apperr.New(apperr.Internal, "the account was removed only in part; read the list again")
}
