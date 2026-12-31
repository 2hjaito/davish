package users

import (
	"context"
	"fmt"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// addKeyLine appends key to name's authorized_keys, unless it is there. It
// acts only on the home getent names when that home, its .ssh and the file
// are the account's own and none is a link, so a path swapped by the account
// cannot send root's write elsewhere; the new file replaces the old one in
// one move.
func addKeyLine(name, key string) string {
	return `set -u
n=` + shellx.Quote(name) + `
k=` + shellx.Quote(key) + `
e=$(getent passwd "$n") || { echo DAVISH_NO_USER; exit 3; }
uid=$(printf '%s' "$e" | cut -d: -f3); gid=$(printf '%s' "$e" | cut -d: -f4); h=$(printf '%s' "$e" | cut -d: -f6)
min=$(awk '$1=="UID_MIN"{print $2}' /etc/login.defs 2>/dev/null); min=${min:-1000}
[ "$uid" -ge "$min" ] || { echo DAVISH_SYSTEM; exit 3; }
[ -d "$h" ] && [ ! -L "$h" ] && [ "$(stat -c %u "$h")" = "$uid" ] || { echo DAVISH_HOME; exit 3; }
s="$h/.ssh"; f="$s/authorized_keys"
[ -L "$s" ] || [ -L "$f" ] && { echo DAVISH_SYMLINK; exit 3; }
if [ -e "$s" ]; then [ -d "$s" ] && [ "$(stat -c %u "$s")" = "$uid" ] || { echo DAVISH_HOME; exit 3; }
else install -d -o "$uid" -g "$gid" -m 700 "$s" || { echo DAVISH_WRITE; exit 3; }; fi
if [ -e "$f" ]; then [ -f "$f" ] && [ "$(stat -c %u "$f")" = "$uid" ] || { echo DAVISH_HOME; exit 3; }
  grep -qxF -- "$k" "$f" && { echo DAVISH_ALREADY; exit 0; }
fi
t=$(mktemp "$s/.davish.XXXXXX") || { echo DAVISH_WRITE; exit 3; }
{ [ -f "$f" ] && cat "$f" && [ -n "$(tail -c1 "$f")" ] && echo; printf '%s\n' "$k"; } > "$t" && chown "$uid:$gid" "$t" && chmod 600 "$t" && mv -f "$t" "$f" || { rm -f "$t"; echo DAVISH_WRITE; exit 3; }
echo DAVISH_ADDED`
}

// PlanAddKey gives the command that adds key to name's authorized_keys.
func (s *Service) PlanAddKey(ctx context.Context, serverID, name, key string) (Plan, error) {
	k, err := checkAddKey(name, key)
	if err != nil {
		return Plan{}, err
	}
	return form(addKeyLine(name, k), s.asRoot(ctx, serverID)), nil
}

func checkAddKey(name, key string) (string, error) {
	if !userName.MatchString(name) {
		return "", apperr.New(apperr.InvalidInput, "not an account name")
	}
	k, err := CleanKey(key)
	if err != nil {
		return "", err
	}
	return k, nil
}

// AddKey runs the confirmed command. It reports whether the key was already
// there.
func (s *Service) AddKey(ctx context.Context, serverID, name, key, command string) (bool, error) {
	k, err := checkAddKey(name, key)
	if err != nil {
		return false, err
	}
	line := addKeyLine(name, k)
	if form(line, s.asRoot(ctx, serverID)).Command != command {
		return false, apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	res, err := s.root.Run(ctx, serverID, app, line, nil)
	if err != nil {
		return false, err
	}
	out := string(res.Stdout)
	switch {
	case res.Exit == 0 && strings.Contains(out, "DAVISH_ALREADY"):
		return true, nil
	case res.Exit == 0 && strings.Contains(out, "DAVISH_ADDED"):
		return false, nil
	case strings.Contains(out, "DAVISH_NO_USER"):
		return false, apperr.New(apperr.InvalidInput, "there is no such account")
	case strings.Contains(out, "DAVISH_SYSTEM"):
		return false, apperr.New(apperr.InvalidInput, "this is a system account; Davish does not add keys to it")
	case strings.Contains(out, "DAVISH_SYMLINK"), strings.Contains(out, "DAVISH_HOME"):
		return false, apperr.New(apperr.InvalidInput, "the account's home, .ssh or authorized_keys is a link or not its own; nothing was written")
	}
	return false, apperr.New(apperr.Internal, "the key could not be added; nothing was written")
}

// JoinKeyName is the file name for the key this device makes to answer an
// account invitation: the account and a random tag, so two invitations to
// the same name never share a file.
func JoinKeyName(user string, tag [3]byte) string {
	return fmt.Sprintf("davish-%s-%x", user, tag)
}
