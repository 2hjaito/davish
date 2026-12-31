package access

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Access groups (ADR 0054): a Linux group, davish-g-<name>, that holds the
// read access to folders once for every member. Each member is still its own
// access user (3.3), only added to the group, so it can be removed alone and
// the log names who logged in. Linux enforces the access; Davish records the
// folders in grants/<group> and takes back exactly those ACL entries.

// GroupPrefix starts every access group's name. Access users may not start
// with it, so a user's own group (useradd --user-group) never takes a group's
// name (threat G2).
const GroupPrefix = "davish-g-"

var groupName = regexp.MustCompile(`^davish-g-[a-z][a-z0-9-]{1,16}$`)

// ErrGroup is returned for a name that is not an access group's.
var ErrGroup = apperr.New(apperr.InvalidInput, "not an access group name: davish-g- then 2 to 17 lowercase letters, digits or dashes")

// ValidGroup reports whether name is an access group name.
func ValidGroup(name string) bool { return groupName.MatchString(name) }

// GroupSpec is an access group to set up on one server.
type GroupSpec struct {
	// Name is the group, davish-g-<name>.
	Name string `json:"name"`
	// Folders are read (rX) for the group, recursively, by ACL, with the
	// default ACL so folders made later are read too.
	Folders []string `json:"folders"`
}

func (g GroupSpec) check() error {
	if !ValidGroup(g.Name) {
		return ErrGroup
	}
	return checkFolders(g.Folders)
}

// checkFolders accepts at most maxFolders distinct folders CheckFolder
// accepts (threats C6, G5).
func checkFolders(fs []string) error {
	if len(fs) > maxFolders {
		return apperr.New(apperr.InvalidInput, "too many folders")
	}
	seen := map[string]bool{}
	for _, f := range fs {
		if err := CheckFolder(f); err != nil {
			return err
		}
		if seen[f] {
			return apperr.New(apperr.InvalidInput, "a folder is listed twice")
		}
		seen[f] = true
	}
	return nil
}

// groupACL is the ACL entry, access and default, a group's folders get; the
// removal takes back these entries and no other.
func groupACLLines(q string, add bool) string {
	if add {
		return `setfacl -R -P -m "g:$g:rX" ` + q + ` && find ` + q + ` -xdev -type d -exec setfacl -m "d:g:$g:rX" {} +`
	}
	return `setfacl -R -P -x "g:$g" ` + q + ` 2>/dev/null; find ` + q + ` -xdev -type d -exec setfacl -x "d:g:$g" {} + 2>/dev/null; ` + TidyACL(q)
}

// tidyLine leaves a path with no ACL, or with no default ACL, when taking
// an entry back left none of the named entries that needed it. Without it a
// folder that had no default ACL keeps an empty one after the account or
// group is gone, and files made there later follow it instead of the umask
// (found by the Users app's tests, ADR 0057).
//
// The access ACL goes only when its mask equals the group entry: then
// removing it changes no one's rights. A mask someone narrowed meanwhile
// (chmod g-w) stays, since removing it would widen the group (threat G4).
const tidyLine = `for f; do a=$(getfacl -cpE "$f" 2>/dev/null) || continue
if ! printf "%s\n" "$a" | grep -qE "^(user|group):[^:]+:"; then
m=$(printf "%s\n" "$a" | sed -n "s/^mask::\(...\)$/\1/p"); g=$(printf "%s\n" "$a" | sed -n "s/^group::\(...\)$/\1/p")
[ -n "$m" ] && [ "$m" = "$g" ] && setfacl -b "$f" 2>/dev/null
fi
if [ -d "$f" ] && ! printf "%s\n" "$a" | grep -qE "^default:(user|group):[^:]+:" && getfacl -cpE "$f" 2>/dev/null | grep -q "^default:"; then setfacl -k "$f"; fi
done; true`

// TidyACL runs tidyLine over the tree q (a quoted path or "$var").
func TidyACL(q string) string {
	return `find ` + q + ` -xdev \( -type d -o -type f \) -exec sh -c ` + shellx.Quote(tidyLine) + ` sh {} + 2>/dev/null`
}

// TidyOne runs tidyLine on q alone, not what is under it: a parent folder
// that only got a pass-through entry.
func TidyOne(q string) string {
	return `sh -c ` + shellx.Quote(tidyLine) + ` sh ` + q + ` 2>/dev/null`
}

// setUpGroupLine makes the group and gives it its folders. Any failure takes
// back what it did.
func setUpGroupLine(g GroupSpec) string {
	undoACL := ""
	for _, f := range g.Folders {
		undoACL += groupACLLines(shellx.Quote(f), false) + "; "
	}
	var b strings.Builder
	b.WriteString(`set -u
g=` + shellx.Quote(g.Name) + `
undo() { ` + undoACL + `groupdel "$g" 2>/dev/null; rm -f ` + grants + `/"$g"; }
[ -f ` + DropIn + ` ] || { echo DAVISH_NOT_SET_UP; exit 3; }
getent group "$g" >/dev/null && { echo DAVISH_EXISTS; exit 3; }
getent passwd "$g" >/dev/null && { echo DAVISH_EXISTS; exit 3; }
[ -L ` + grants + ` ] || [ -L ` + grants + `/"$g" ] && { echo DAVISH_SYMLINK; exit 3; }
`)
	if len(g.Folders) > 0 {
		b.WriteString(`command -v setfacl >/dev/null || { echo DAVISH_NO_ACL; exit 3; }
`)
		for _, f := range g.Folders {
			q := shellx.Quote(f)
			b.WriteString(`[ -d ` + q + ` ] && [ ! -L ` + q + ` ] || { echo DAVISH_FOLDER; exit 3; }
`)
		}
	}
	b.WriteString(`groupadd "$g" || { echo DAVISH_GROUPADD; exit 3; }
install -d -o root -g root -m 755 ` + grants + ` || { undo; echo DAVISH_WRITE; exit 3; }
` + writeFile(grants+"/"+g.Name, strings.Join(g.Folders, "\n")+"\n") + ` || { undo; echo DAVISH_WRITE; exit 3; }
`)
	for _, f := range g.Folders {
		b.WriteString(groupACLLines(shellx.Quote(f), true) + ` || { undo; echo DAVISH_ACL; exit 3; }
`)
	}
	b.WriteString(`echo DAVISH_GROUP_CREATED`)
	return b.String()
}

// listGroupLine prints, changing nothing, what removing the group takes
// away; removeGroupLine removes exactly that, from the same paths (rule 1
// of INCIDENT-296).
func listGroupLine(name string) string {
	return `g=` + shellx.Quote(name) + `
echo --group--; getent group "$g" | cut -d: -f1
echo --members--; getent group "$g" | cut -d: -f4 | tr ',' '\n'
echo --grants--; [ -f ` + grants + `/"$g" ] && cat ` + grants + `/"$g"
true`
}

// GroupRemoval is what removing an access group would take away. Members
// are removed first, each as an access user; a group with members left is
// not removed.
type GroupRemoval struct {
	Group   bool     `json:"group"`
	Members []string `json:"members"`
	Folders []string `json:"folders"`
}

// ParseGroupRemoval reads listGroupLine's output.
func ParseGroupRemoval(out []byte) GroupRemoval {
	sec := sections(out)
	r := GroupRemoval{Members: []string{}, Folders: []string{}}
	r.Group = first(sec["group"]) != ""
	for _, l := range sec["members"] {
		if l = strings.TrimSpace(l); l != "" {
			r.Members = append(r.Members, l)
		}
	}
	for _, l := range sec["grants"] {
		if l = strings.TrimSpace(l); l != "" {
			r.Folders = append(r.Folders, l)
		}
	}
	return r
}

// removeGroupLine takes back the group's ACL entries on the folders in its
// grants file, and nothing else, then removes the group. It refuses while
// the group has members, and a group Davish did not make (no grants file).
func removeGroupLine(name string) string {
	return `set -u
g=` + shellx.Quote(name) + `
getent group "$g" >/dev/null || { echo DAVISH_NO_GROUP; exit 3; }
[ -f ` + grants + `/"$g" ] && [ ! -L ` + grants + `/"$g" ] || { echo DAVISH_NOT_OURS; exit 3; }
[ -z "$(getent group "$g" | cut -d: -f4)" ] || { echo DAVISH_MEMBERS; exit 3; }
if command -v setfacl >/dev/null; then
  while IFS= read -r f; do
    [ -n "$f" ] && [ -d "$f" ] && [ ! -L "$f" ] || continue
    ` + groupACLLines(`"$f"`, false) + `
  done < ` + grants + `/"$g"
fi
groupdel "$g" || { echo DAVISH_GROUPDEL; exit 3; }
rm -f ` + grants + `/"$g"
echo DAVISH_GROUP_REMOVED`
}

// GroupPlan is what the confirmations show for an access group.
type GroupPlan struct {
	SetUp  Plan `json:"setUp"`
	Remove Plan `json:"remove"`
	// List is the read-only command that tells what Remove takes away.
	List Plan `json:"list"`
}

// PlanGroup gives the commands for g. root is whether the login is root.
func PlanGroup(g GroupSpec, root bool) (GroupPlan, error) {
	if err := g.check(); err != nil {
		return GroupPlan{}, err
	}
	return GroupPlan{
		SetUp:  form(setUpGroupLine(g), root),
		Remove: form(removeGroupLine(g.Name), root),
		List:   form(listGroupLine(g.Name), root),
	}, nil
}

// SetUpGroup makes g. command must be PlanGroup's SetUp command for g.
func SetUpGroup(ctx context.Context, root Runner, serverID string, g GroupSpec, asRoot bool, command string) error {
	plan, err := PlanGroup(g, asRoot)
	if err != nil {
		return err
	}
	if command != plan.SetUp.Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	res, err := root.Run(ctx, serverID, app, setUpGroupLine(g), nil)
	if err != nil {
		return err
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_GROUP_CREATED") {
		return userFailure(res)
	}
	return nil
}

// ListGroupRemoval reads what removing name takes away, changing nothing.
func ListGroupRemoval(ctx context.Context, root Runner, serverID, name string) (GroupRemoval, error) {
	if !ValidGroup(name) {
		return GroupRemoval{}, ErrGroup
	}
	res, err := root.Run(ctx, serverID, app, listGroupLine(name), nil)
	if err != nil {
		return GroupRemoval{}, err
	}
	return ParseGroupRemoval(res.Stdout), nil
}

// RemoveGroup removes name. command must be PlanGroup's Remove command.
func RemoveGroup(ctx context.Context, root Runner, serverID, name string, asRoot bool, command string) error {
	if !ValidGroup(name) {
		return ErrGroup
	}
	if command != form(removeGroupLine(name), asRoot).Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	res, err := root.Run(ctx, serverID, app, removeGroupLine(name), nil)
	if err != nil {
		return err
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_GROUP_REMOVED") {
		return userFailure(res)
	}
	return nil
}

// changeGroupLine gives the group the folders in want, from old, the
// folders its grants file holds now. It stops when the file holds anything
// else (someone changed it since the listing), records the union before it
// touches an ACL, gives the new folders, takes back the group's entries on
// the dropped ones and nothing else, then records want.
func changeGroupLine(name string, old, want []string) string {
	var added, dropped []string
	for _, f := range want {
		if !slices.Contains(old, f) {
			added = append(added, f)
		}
	}
	for _, f := range old {
		if !slices.Contains(want, f) {
			dropped = append(dropped, f)
		}
	}
	union := append(slices.Clone(old), added...)
	var b strings.Builder
	b.WriteString(`set -u
g=` + shellx.Quote(name) + `
getent group "$g" >/dev/null || { echo DAVISH_NO_GROUP; exit 3; }
[ -f ` + grants + `/"$g" ] && [ ! -L ` + grants + `/"$g" ] || { echo DAVISH_NOT_OURS; exit 3; }
[ "$(cat ` + grants + `/"$g")" = ` + shellx.Quote(strings.Join(old, "\n")) + ` ] || { echo DAVISH_STALE; exit 3; }
`)
	if len(added)+len(dropped) > 0 {
		b.WriteString(`command -v setfacl >/dev/null || { echo DAVISH_NO_ACL; exit 3; }
`)
	}
	for _, f := range added {
		q := shellx.Quote(f)
		b.WriteString(`[ -d ` + q + ` ] && [ ! -L ` + q + ` ] || { echo DAVISH_FOLDER; exit 3; }
`)
	}
	b.WriteString(writeFile(grants+"/"+name, strings.Join(union, "\n")+"\n") + ` || { echo DAVISH_WRITE; exit 3; }
`)
	for _, f := range added {
		b.WriteString(groupACLLines(shellx.Quote(f), true) + ` || { echo DAVISH_ACL; exit 3; }
`)
	}
	for _, f := range dropped {
		q := shellx.Quote(f)
		b.WriteString(`if [ -d ` + q + ` ] && [ ! -L ` + q + ` ]; then ` + groupACLLines(q, false) + `; fi
`)
	}
	b.WriteString(writeFile(grants+"/"+name, strings.Join(want, "\n")+"\n") + ` || { echo DAVISH_WRITE; exit 3; }
echo DAVISH_GROUP_CHANGED`)
	return b.String()
}

// GroupChange is what changing a group's folders does, for the
// confirmation: the folders it gives, those it takes back, and who loses
// or gains them.
type GroupChange struct {
	Plan    Plan     `json:"plan"`
	Old     []string `json:"old"`
	Added   []string `json:"added"`
	Dropped []string `json:"dropped"`
	Members []string `json:"members"`
}

// PlanGroupChange gives the command that changes g's folders from old, the
// folders the server's grants file holds, and members, the group's members.
func PlanGroupChange(g GroupSpec, old, members []string, root bool) (GroupChange, error) {
	if err := g.check(); err != nil {
		return GroupChange{}, err
	}
	c := GroupChange{Old: old, Added: []string{}, Dropped: []string{}, Members: members}
	for _, f := range g.Folders {
		if !slices.Contains(old, f) {
			c.Added = append(c.Added, f)
		}
	}
	for _, f := range old {
		if !slices.Contains(g.Folders, f) {
			c.Dropped = append(c.Dropped, f)
		}
	}
	if len(c.Added)+len(c.Dropped) == 0 {
		return GroupChange{}, apperr.New(apperr.InvalidInput, "the folders are the same as now")
	}
	c.Plan = form(changeGroupLine(g.Name, old, g.Folders), root)
	return c, nil
}

// ChangeGroup changes g's folders from old. command must be
// PlanGroupChange's for the same g and old.
func ChangeGroup(ctx context.Context, root Runner, serverID string, g GroupSpec, old []string, asRoot bool, command string) error {
	c, err := PlanGroupChange(g, old, nil, asRoot)
	if err != nil {
		return err
	}
	if command != c.Plan.Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	res, err := root.Run(ctx, serverID, app, changeGroupLine(g.Name, old, g.Folders), nil)
	if err != nil {
		return err
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_GROUP_CHANGED") {
		if strings.Contains(string(res.Stdout), "DAVISH_STALE") {
			return apperr.New(apperr.FSStale, "the group's folders changed on the server since they were listed; look again")
		}
		return userFailure(res)
	}
	return nil
}
