package users

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strings"

	"davish/internal/access"
	"davish/internal/apperr"
	"davish/internal/docker"
	"davish/internal/shellx"
)

// Grants is what an account may do beyond its own home (ADR 0057 §2). The
// zero value grants nothing.
type Grants struct {
	Folders  []FolderGrant  `json:"folders"`
	Services []ServiceGrant `json:"services"`
	// Containers are single Docker containers the account may act on by
	// sudo, without the docker group (ADR 0060).
	Containers []ContainerGrant `json:"containers"`
	// Nginx is nginx -t and a reload of nginx.service.
	Nginx bool `json:"nginx"`
	// Docker is the docker group: as good as root.
	Docker bool `json:"docker"`
	// Journal is the systemd-journal group: every service's log.
	Journal bool `json:"journal"`
	// Sudo is the sudo (or wheel) group: root.
	Sudo bool `json:"sudo"`
	// Cron is a crontab of its own.
	Cron bool `json:"cron"`
}

// FolderGrant is a folder shared with the account, by ACL, with everything
// in it and what is made in it later.
type FolderGrant struct {
	Path  string `json:"path"`
	Write bool   `json:"write"`
}

// ServiceGrant is what the account may do to one systemd service, by sudo.
type ServiceGrant struct {
	Unit    string   `json:"unit"`
	Actions []string `json:"actions"`
}

// ContainerGrant is what the account may do to one Docker container, by
// sudo: actions from docker.GrantActions.
type ContainerGrant struct {
	Name    string   `json:"name"`
	Actions []string `json:"actions"`
}

// Actions a service grant may hold, in the order they are written.
var serviceActions = []string{"start", "stop", "restart", "reload"}

// unitName is a service unit, template instances included; nothing that
// sudoers or the shell reads specially.
var unitName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9@._-]{0,99}\.service$`)

// Record is where Davish keeps which folders it shared with an account and
// which parent folders it opened for passing through, so it can take back
// exactly those (an ACL alone does not say who set it).
const Record = "/etc/davish-users"

// Sudoers is the account's own sudoers file; no other is ever written.
func Sudoers(name string) string { return "/etc/sudoers.d/davish-u-" + name }

func (g Grants) check() (Grants, error) {
	out := Grants{Folders: []FolderGrant{}, Services: []ServiceGrant{}, Containers: []ContainerGrant{}, Nginx: g.Nginx, Docker: g.Docker, Journal: g.Journal, Sudo: g.Sudo, Cron: g.Cron}
	if len(g.Folders) > 20 {
		return Grants{}, apperr.New(apperr.InvalidInput, "at most 20 folders")
	}
	seen := map[string]bool{}
	for _, f := range g.Folders {
		if err := access.CheckFolder(f.Path); err != nil {
			return Grants{}, err
		}
		if seen[f.Path] {
			return Grants{}, apperr.New(apperr.InvalidInput, "a folder is listed twice")
		}
		seen[f.Path] = true
		out.Folders = append(out.Folders, f)
	}
	sort.Slice(out.Folders, func(i, j int) bool { return out.Folders[i].Path < out.Folders[j].Path })
	units := map[string]bool{}
	for _, s := range g.Services {
		if !unitName.MatchString(s.Unit) {
			return Grants{}, apperr.New(apperr.InvalidInput, "not a service unit: "+s.Unit)
		}
		if s.Unit == "nginx.service" {
			return Grants{}, apperr.New(apperr.InvalidInput, "nginx is granted with its own switch")
		}
		if units[s.Unit] {
			return Grants{}, apperr.New(apperr.InvalidInput, "a service is listed twice")
		}
		units[s.Unit] = true
		var acts []string
		for _, a := range serviceActions {
			if slices.Contains(s.Actions, a) {
				acts = append(acts, a)
			}
		}
		for _, a := range s.Actions {
			if !slices.Contains(serviceActions, a) {
				return Grants{}, apperr.New(apperr.InvalidInput, "not a service action: "+a)
			}
		}
		if len(acts) > 0 {
			out.Services = append(out.Services, ServiceGrant{Unit: s.Unit, Actions: acts})
		}
	}
	if len(out.Services) > 50 {
		return Grants{}, apperr.New(apperr.InvalidInput, "at most 50 services")
	}
	sort.Slice(out.Services, func(i, j int) bool { return out.Services[i].Unit < out.Services[j].Unit })
	names := map[string]bool{}
	for _, c := range g.Containers {
		if err := docker.CheckName(c.Name); err != nil || len(c.Name) > 128 {
			return Grants{}, apperr.New(apperr.InvalidInput, "not a container name: "+c.Name)
		}
		if names[c.Name] {
			return Grants{}, apperr.New(apperr.InvalidInput, "a container is listed twice")
		}
		names[c.Name] = true
		for _, a := range c.Actions {
			if !slices.Contains(docker.GrantActions, a) {
				return Grants{}, apperr.New(apperr.InvalidInput, "not a container action: "+a)
			}
		}
		var acts []string
		for _, a := range docker.GrantActions {
			if slices.Contains(c.Actions, a) {
				acts = append(acts, a)
			}
		}
		if len(acts) > 0 {
			out.Containers = append(out.Containers, ContainerGrant{Name: c.Name, Actions: acts})
		}
	}
	if len(out.Containers) > 50 {
		return Grants{}, apperr.New(apperr.InvalidInput, "at most 50 containers")
	}
	sort.Slice(out.Containers, func(i, j int) bool { return out.Containers[i].Name < out.Containers[j].Name })
	return out, nil
}

// sudoersText is the account's sudoers file for g: one line per command, by
// absolute path, with no wildcard; "" when g allows nothing by sudo.
func sudoersText(name string, g Grants) string {
	var b strings.Builder
	for _, s := range g.Services {
		for _, a := range s.Actions {
			b.WriteString(name + " ALL=(root) NOPASSWD: SYSTEMCTL " + a + " " + s.Unit + "\n")
		}
	}
	if g.Nginx {
		b.WriteString(name + " ALL=(root) NOPASSWD: NGINX -t\n")
		b.WriteString(name + " ALL=(root) NOPASSWD: SYSTEMCTL reload nginx.service\n")
	}
	// Single containers (ADR 0060), with the list the Docker window needs to
	// show them. The arguments are the ones that window runs.
	if len(g.Containers) > 0 {
		b.WriteString(name + " ALL=(root) NOPASSWD: DOCKER " + strings.Join(docker.ListArgs(), " ") + "\n")
	}
	for _, c := range g.Containers {
		for _, a := range c.Actions {
			b.WriteString(name + " ALL=(root) NOPASSWD: DOCKER " + strings.Join(docker.GrantArgs(a, c.Name), " ") + "\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "# Written by Davish (Users). Davish rewrites this file; edits are lost.\n" + b.String()
}

// grantsReadLine prints what the account has now, changing nothing.
func grantsReadLine(name string) string {
	return `set -u
n=` + shellx.Quote(name) + `
getent passwd "$n" >/dev/null || { echo DAVISH_NO_USER; exit 3; }
echo "G	$(id -Gn "$n")"
for g in docker systemd-journal sudo wheel; do getent group "$g" >/dev/null && echo "H	$g"; done
f=` + Record + `/"$n"
[ -f "$f" ] && [ ! -L "$f" ] && sed 's/^/R	/' "$f"
s=` + shellx.Quote(Sudoers(name)) + `
[ -f "$s" ] && [ ! -L "$s" ] && sed 's/^/S	/' "$s"
if [ -e /etc/cron.allow ]; then grep -qx "$n" /etc/cron.allow && echo "C	yes" || echo "C	no"
else grep -qx "$n" /etc/cron.deny 2>/dev/null && echo "C	no" || echo "C	yes"; fi
echo DAVISH_READ`
}

// Current is what an account has now, as Davish can tell.
type Current struct {
	Grants Grants `json:"grants"`
	// Opened are parent folders Davish gave pass-through (x) to.
	Opened []string `json:"opened"`
	// Has is which of the docker, systemd-journal, sudo and wheel groups
	// exist on the server.
	Has []string `json:"has"`
	// Foreign is a sudoers line in the account's Davish file that Davish
	// did not write; the file is then not touched.
	Foreign bool `json:"foreign"`
}

var (
	svcLine    = regexp.MustCompile(`^\S+ ALL=\(root\) NOPASSWD: /\S*/systemctl (start|stop|restart|reload) (\S+\.service)$`)
	nginxTest  = regexp.MustCompile(`^\S+ ALL=\(root\) NOPASSWD: /\S*/nginx -t$`)
	dockerRule = regexp.MustCompile(`^\S+ ALL=\(root\) NOPASSWD: /\S*/docker (.+)$`)
)

// ParseCurrent reads grantsReadLine's output.
func ParseCurrent(out []byte) Current {
	// Lists are never null in JSON: the window adds to them.
	c := Current{Grants: Grants{Folders: []FolderGrant{}, Services: []ServiceGrant{}, Containers: []ContainerGrant{}}, Opened: []string{}, Has: []string{}}
	acts := map[string][]string{}
	boxes := map[string][]string{}
	list := false
	nginx := 0
	for _, l := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(l, "\t")
		if !ok {
			continue
		}
		switch k {
		case "G":
			for _, g := range strings.Fields(v) {
				switch g {
				case "docker":
					c.Grants.Docker = true
				case "systemd-journal":
					c.Grants.Journal = true
				case "sudo", "wheel":
					c.Grants.Sudo = true
				}
			}
		case "H":
			c.Has = append(c.Has, v)
		case "R":
			mode, p, ok := strings.Cut(v, " ")
			switch {
			case !ok:
			case mode == "r" || mode == "w":
				c.Grants.Folders = append(c.Grants.Folders, FolderGrant{Path: p, Write: mode == "w"})
			case mode == "x":
				c.Opened = append(c.Opened, p)
			}
		case "S":
			if strings.HasPrefix(v, "#") || strings.TrimSpace(v) == "" || strings.HasPrefix(v, "Cmnd_Alias") {
				continue
			}
			m := svcLine.FindStringSubmatch(v)
			switch {
			case m != nil && m[2] == "nginx.service" && m[1] == "reload":
				nginx++
			case m != nil && m[2] != "nginx.service":
				acts[m[2]] = append(acts[m[2]], m[1])
			case nginxTest.MatchString(v):
				nginx++
			case dockerRule.MatchString(v):
				args := dockerRule.FindStringSubmatch(v)[1]
				if args == strings.Join(docker.ListArgs(), " ") {
					list = true
				} else if a, n, ok := docker.ParseGrant(args); ok {
					boxes[n] = append(boxes[n], a)
				} else {
					c.Foreign = true
				}
			default:
				c.Foreign = true
			}
		case "C":
			c.Grants.Cron = v == "yes"
		}
	}
	units := make([]string, 0, len(acts))
	for u := range acts {
		units = append(units, u)
	}
	sort.Strings(units)
	for _, u := range units {
		c.Grants.Services = append(c.Grants.Services, ServiceGrant{Unit: u, Actions: acts[u]})
	}
	names := make([]string, 0, len(boxes))
	for n := range boxes {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		c.Grants.Containers = append(c.Grants.Containers, ContainerGrant{Name: n, Actions: boxes[n]})
	}
	// The list goes with the containers: one without the other is not
	// what Davish writes.
	if list != (len(names) > 0) {
		c.Foreign = true
	}
	c.Grants.Nginx = nginx == 2
	if nginx == 1 {
		c.Foreign = true
	}
	return c
}

// ReadGrants reads what name has now.
func (s *Service) ReadGrants(ctx context.Context, serverID, name string) (Current, error) {
	if !userName.MatchString(name) {
		return Current{}, apperr.New(apperr.InvalidInput, "not an account name")
	}
	res, err := s.root.Run(ctx, serverID, app, grantsReadLine(name), nil)
	if err != nil {
		return Current{}, err
	}
	if strings.Contains(string(res.Stdout), "DAVISH_NO_USER") {
		return Current{}, apperr.New(apperr.InvalidInput, "there is no such account")
	}
	if res.Exit != 0 || !strings.Contains(string(res.Stdout), "DAVISH_READ") {
		return Current{}, apperr.New(apperr.Internal, "the account's rights could not be read")
	}
	return ParseCurrent(res.Stdout), nil
}

// Change is what applying a Grants does, for the confirmation to list.
type Change struct {
	Add    []string `json:"add"`
	Remove []string `json:"remove"`
}

// GrantPlan is the confirmation: the change in words and the command.
type GrantPlan struct {
	Change Change `json:"change"`
	Plan   Plan   `json:"plan"`
}

// diff tells what moves cur to want, in the words the dialog shows (stable
// keys the UI translates: "folder-r /srv/x", "group docker", …).
func diff(cur Current, want Grants) Change {
	c := Change{Add: []string{}, Remove: []string{}}
	has := map[string]bool{}
	for _, f := range cur.Grants.Folders {
		has[folderKey(f)] = true
	}
	wants := map[string]bool{}
	for _, f := range want.Folders {
		wants[folderKey(f)] = true
		if !has[folderKey(f)] {
			c.Add = append(c.Add, folderKey(f))
		}
	}
	for _, f := range cur.Grants.Folders {
		if !wants[folderKey(f)] {
			c.Remove = append(c.Remove, folderKey(f))
		}
	}
	sudoNow, sudoWant := sudoersKeys(cur.Grants), sudoersKeys(want)
	for _, k := range sudoWant {
		if !slices.Contains(sudoNow, k) {
			c.Add = append(c.Add, k)
		}
	}
	for _, k := range sudoNow {
		if !slices.Contains(sudoWant, k) {
			c.Remove = append(c.Remove, k)
		}
	}
	for _, g := range []struct {
		key       string
		now, want bool
	}{{"group docker", cur.Grants.Docker, want.Docker}, {"group systemd-journal", cur.Grants.Journal, want.Journal}, {"group sudo", cur.Grants.Sudo, want.Sudo}, {"cron", cur.Grants.Cron, want.Cron}} {
		switch {
		case g.want && !g.now:
			c.Add = append(c.Add, g.key)
		case !g.want && g.now:
			c.Remove = append(c.Remove, g.key)
		}
	}
	return c
}

func folderKey(f FolderGrant) string {
	if f.Write {
		return "folder-w " + f.Path
	}
	return "folder-r " + f.Path
}

func sudoersKeys(g Grants) []string {
	var k []string
	for _, s := range g.Services {
		for _, a := range s.Actions {
			k = append(k, "service "+a+" "+s.Unit)
		}
	}
	if g.Nginx {
		k = append(k, "nginx")
	}
	for _, c := range g.Containers {
		for _, a := range c.Actions {
			k = append(k, "container "+a+" "+c.Name)
		}
	}
	return k
}

// sudoGroup is the admin group the server has: sudo, or wheel without it.
func sudoGroup(has []string) string {
	if slices.Contains(has, "sudo") || !slices.Contains(has, "wheel") {
		return "sudo"
	}
	return "wheel"
}

// applyLine moves name from cur to want. It touches only: the ACL entries
// of name on the folders granted before or now, x entries on the parents it
// opened, the account's membership of docker, systemd-journal and the admin
// groups, its line in cron.allow / cron.deny, its own sudoers file and its
// record. Everything that can be checked is checked before the first change:
// the folders, the groups, the sudoers file (visudo), and that the account
// is not the one Davish logs in with when its admin rights would go.
func applyLine(name string, cur Current, want Grants) string {
	q := shellx.Quote
	var b strings.Builder
	b.WriteString(`set -u
n=` + q(name) + `
getent passwd "$n" >/dev/null || { echo DAVISH_NO_USER; exit 3; }
rec=` + Record + `/"$n"
sud=` + q(Sudoers(name)) + `
[ -L ` + Record + ` ] || [ -L "$rec" ] || [ -L "$sud" ] && { echo DAVISH_SYMLINK; exit 3; }
`)
	// Checks.
	if len(want.Folders) > 0 || len(cur.Grants.Folders) > 0 || len(cur.Opened) > 0 {
		b.WriteString(`command -v setfacl >/dev/null || { echo DAVISH_NO_ACL; exit 3; }
`)
	}
	for _, f := range want.Folders {
		p := q(f.Path)
		b.WriteString(`[ -d ` + p + ` ] && [ ! -L ` + p + ` ] || { echo DAVISH_FOLDER; exit 3; }
`)
	}
	if want.Docker && !cur.Grants.Docker {
		b.WriteString(`getent group docker >/dev/null || { echo DAVISH_NO_GROUP; exit 3; }
`)
	}
	if want.Journal && !cur.Grants.Journal {
		b.WriteString(`getent group systemd-journal >/dev/null || { echo DAVISH_NO_GROUP; exit 3; }
`)
	}
	if cur.Grants.Sudo && !want.Sudo {
		// sudo sets SUDO_USER to the login; root's login has no UID in range.
		b.WriteString(`[ "$n" = "${SUDO_USER:-}" ] && { echo DAVISH_SELF; exit 3; }
`)
	}
	text := sudoersText(name, want)
	if text != "" {
		if strings.Contains(text, ": SYSTEMCTL ") {
			b.WriteString(`sc=$(command -v systemctl) || { echo DAVISH_NO_SYSTEMCTL; exit 3; }
`)
		}
		if len(want.Containers) > 0 {
			b.WriteString(`dk=$(command -v docker) || { echo DAVISH_NO_DOCKER; exit 3; }
`)
		}
		// Each placeholder is replaced where it stands, after "NOPASSWD: ",
		// never inside a container or unit name that holds the same word.
		b.WriteString(`ng=$(command -v nginx || echo /usr/sbin/nginx)
t=$(mktemp /etc/sudoers.d/.davish.XXXXXX) || { echo DAVISH_WRITE; exit 3; }
printf '%s' ` + q(text) + ` | sed "s#NOPASSWD: SYSTEMCTL #NOPASSWD: ${sc:-} #; s#NOPASSWD: NGINX #NOPASSWD: $ng #; s#NOPASSWD: DOCKER #NOPASSWD: ${dk:-} #" > "$t" && chmod 440 "$t" && chown root:root "$t" && visudo -cf "$t" >/dev/null || { rm -f "$t"; echo DAVISH_SUDOERS; exit 3; }
`)
	}
	// Empty ACLs left by taking entries back go, without widening anyone's
	// rights (access.TidyACL, shared with Davish Access).
	// Changes. Folders: take back what is no longer wanted (or wanted with
	// another mode) and the parents opened before, then grant what is
	// wanted. -P: never follow a link out of the tree.
	keep := map[string]bool{}
	for _, f := range want.Folders {
		keep[folderKey(f)] = true
	}
	for _, f := range cur.Grants.Folders {
		if keep[folderKey(f)] {
			continue
		}
		p := q(f.Path)
		b.WriteString(`[ -d ` + p + ` ] && [ ! -L ` + p + ` ] && { setfacl -R -P -x "u:$n" ` + p + ` 2>/dev/null; find ` + p + ` -xdev -type d -exec setfacl -x "d:u:$n" {} + 2>/dev/null; ` + access.TidyACL(p) + `; }
`)
	}
	for _, f := range cur.Opened {
		b.WriteString(`[ -d ` + q(f) + ` ] && [ ! -L ` + q(f) + ` ] && { setfacl -x "u:$n" ` + q(f) + ` 2>/dev/null; ` + access.TidyOne(q(f)) + `; }
`)
	}
	b.WriteString(`opened=""
fail() { [ -n "${t:-}" ] && rm -f "$t"; echo "$1"; exit 4; }
`)
	for _, f := range want.Folders {
		p := q(f.Path)
		perm := "rX"
		if f.Write {
			perm = "rwX"
		}
		b.WriteString(`setfacl -R -P -m "u:$n:` + perm + `" ` + p + ` && find ` + p + ` -xdev -type d -exec setfacl -m "d:u:$n:` + perm + `" {} + || fail DAVISH_ACL
d=` + p + `; while d=$(dirname "$d"); [ "$d" != / ]; do su -s /bin/sh "$n" -c 'test -x "$1"' sh "$d" 2>/dev/null || { setfacl -m "u:$n:x" "$d" && opened="$opened$d
"; } || fail DAVISH_ACL; done
`)
	}
	var rec strings.Builder
	for _, f := range want.Folders {
		m := "r"
		if f.Write {
			m = "w"
		}
		rec.WriteString(m + " " + f.Path + "\n")
	}
	b.WriteString(`install -d -o root -g root -m 755 ` + Record + ` || fail DAVISH_WRITE
r=$(mktemp ` + Record + `/.davish.XXXXXX) && { printf '%s' ` + q(rec.String()) + `; printf '%s' "$opened" | sort -u | sed '/^$/d; s/^/x /'; } > "$r" && chmod 600 "$r" && mv -f "$r" "$rec" || fail DAVISH_WRITE
`)
	// Groups. Taking the admin right away leaves both sudo and wheel.
	switch {
	case want.Docker && !cur.Grants.Docker:
		b.WriteString(`gpasswd -a "$n" docker >/dev/null || fail DAVISH_GROUP
`)
	case !want.Docker && cur.Grants.Docker:
		b.WriteString(`gpasswd -d "$n" docker >/dev/null || fail DAVISH_GROUP
`)
	}
	switch {
	case want.Journal && !cur.Grants.Journal:
		b.WriteString(`gpasswd -a "$n" systemd-journal >/dev/null || fail DAVISH_GROUP
`)
	case !want.Journal && cur.Grants.Journal:
		b.WriteString(`gpasswd -d "$n" systemd-journal >/dev/null || fail DAVISH_GROUP
`)
	}
	switch {
	case want.Sudo && !cur.Grants.Sudo:
		b.WriteString(`gpasswd -a "$n" ` + sudoGroup(cur.Has) + ` >/dev/null || fail DAVISH_GROUP
`)
	case !want.Sudo && cur.Grants.Sudo:
		b.WriteString(`for g in sudo wheel; do id -Gn "$n" | tr ' ' '\n' | grep -qx "$g" && { gpasswd -d "$n" "$g" >/dev/null || fail DAVISH_GROUP; }; done
`)
	}
	// Cron: cron.allow when the server has one, else cron.deny.
	if want.Cron != cur.Grants.Cron {
		if want.Cron {
			b.WriteString(`if [ -e /etc/cron.allow ]; then echo "$n" >> /etc/cron.allow; elif [ -e /etc/cron.deny ]; then sed -i "/^$n\$/d" /etc/cron.deny; fi || fail DAVISH_CRON
`)
		} else {
			b.WriteString(`if [ -e /etc/cron.allow ]; then sed -i "/^$n\$/d" /etc/cron.allow; else echo "$n" >> /etc/cron.deny; fi || fail DAVISH_CRON
`)
		}
	}
	if text != "" {
		b.WriteString(`mv -f "$t" "$sud" || fail DAVISH_WRITE
`)
	} else {
		b.WriteString(`rm -f "$sud"
`)
	}
	b.WriteString(`echo DAVISH_APPLIED`)
	return b.String()
}

// PlanGrants reads what name has and gives the change to want.
func (s *Service) PlanGrants(ctx context.Context, serverID, name string, want Grants) (GrantPlan, error) {
	_, _, p, err := s.planGrants(ctx, serverID, name, want)
	return p, err
}

func (s *Service) planGrants(ctx context.Context, serverID, name string, want Grants) (Current, Grants, GrantPlan, error) {
	w, err := want.check()
	if err != nil {
		return Current{}, Grants{}, GrantPlan{}, err
	}
	cur, err := s.ReadGrants(ctx, serverID, name)
	if err != nil {
		return Current{}, Grants{}, GrantPlan{}, err
	}
	if cur.Foreign {
		return Current{}, Grants{}, GrantPlan{}, apperr.New(apperr.InvalidInput, Sudoers(name)+" holds lines Davish did not write; edit it by hand")
	}
	return cur, w, GrantPlan{Change: diff(cur, w), Plan: form(applyLine(name, cur, w), s.asRoot(ctx, serverID))}, nil
}

// ApplyGrants runs the confirmed command. The account is read again: if it
// changed since the plan, the command differs and nothing runs.
func (s *Service) ApplyGrants(ctx context.Context, serverID, name string, want Grants, command string) error {
	cur, w, p, err := s.planGrants(ctx, serverID, name, want)
	if err != nil {
		return err
	}
	if p.Plan.Command != command {
		return apperr.New(apperr.FSStale, "the account changed since the command was confirmed")
	}
	res, err := s.root.Run(ctx, serverID, app, applyLine(name, cur, w), nil)
	if err != nil {
		return err
	}
	out := string(res.Stdout)
	if res.Exit == 0 && strings.Contains(out, "DAVISH_APPLIED") {
		return nil
	}
	switch {
	case strings.Contains(out, "DAVISH_SUDOERS"):
		return apperr.New(apperr.Internal, "visudo refused the sudoers file; nothing was changed")
	case strings.Contains(out, "DAVISH_NO_ACL"):
		return apperr.New(apperr.CmdMissing, "setfacl is not on this server (package acl); nothing was changed")
	case strings.Contains(out, "DAVISH_FOLDER"):
		return apperr.New(apperr.InvalidInput, "a folder does not exist or is a link; nothing was changed")
	case strings.Contains(out, "DAVISH_NO_DOCKER"):
		return apperr.New(apperr.CmdMissing, "docker is not on this server; nothing was changed")
	case strings.Contains(out, "DAVISH_NO_GROUP"):
		return apperr.New(apperr.InvalidInput, "the server has no such group (is Docker installed?); nothing was changed")
	case strings.Contains(out, "DAVISH_SELF"):
		return apperr.New(apperr.InvalidInput, "this is the account Davish logs in with: taking its admin right would lock Davish out; nothing was changed")
	case strings.Contains(out, "DAVISH_SYMLINK"):
		return apperr.New(apperr.InvalidInput, "a link stands where Davish keeps its own files; nothing was changed")
	case res.Exit == 3:
		return apperr.New(apperr.Internal, "the rights could not be changed; nothing was changed")
	}
	return apperr.New(apperr.Internal, "the rights were changed only in part; read the account again to see where it stopped")
}
