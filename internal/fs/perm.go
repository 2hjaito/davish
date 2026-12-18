package fs

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// KeepMode in a PermRequest leaves the mode as it is.
const KeepMode = -1

// PermRequest is a change of mode, owner or group for items of one folder.
// Nothing goes into a folder: only the items named change.
type PermRequest struct {
	Paths []string `json:"paths"`
	// Mode is the new permission bits, 0 to 0o777, or KeepMode.
	Mode int `json:"mode"`
	// Owner and Group are account names; empty leaves them as they are.
	Owner string `json:"owner"`
	Group string `json:"group"`
}

// PermPlan is what the permissions dialog shows before anything changes.
type PermPlan struct {
	// Items are the entries as they are now, in the order asked.
	Items []Entry `json:"items"`
	// Command is exactly what Perm runs on the server.
	Command string `json:"command"`
	// Sudo is the same with sudo, for a terminal when the server refuses.
	Sudo string `json:"sudo"`
	// SSH marks items in or of a .ssh folder: sshd refuses keys others can
	// read or write, so a wrong mode there can lock the login out.
	SSH bool `json:"ssh"`
}

// Accounts are the names a chown may pick from, as /etc/passwd and
// /etc/group list them.
type Accounts struct {
	Users  []Account `json:"users"`
	Groups []Account `json:"groups"`
}

// Account is a user or a group with its id.
type Account struct {
	Name string `json:"name"`
	ID   uint32 `json:"id"`
}

// accountName is what useradd and groupadd accept, so a name never reads
// as an option or carries a separator.
var accountName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,31}\$?$`)

// PlanPerm describes how req would be carried out. The folder must be one
// no one but root and the login can rename things in (TrustedDir), so a
// name cannot be swapped for a link between this check and the change.
// Links are refused: chmod would change what they point to.
func (s *Service) PlanPerm(_ context.Context, serverID string, req PermRequest) (PermPlan, error) {
	dir, names, err := sameFolder(req.Paths)
	if err != nil {
		return PermPlan{}, err
	}
	cmds, err := permCommands(req, names)
	if err != nil {
		return PermPlan{}, err
	}
	if s.sftpOnly(serverID) {
		return PermPlan{}, apperr.New(apperr.InvalidInput, "permissions need a shell")
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return PermPlan{}, err
	}
	at, err := TrustedDir(sc, dir)
	if err != nil {
		return PermPlan{}, err
	}
	plan := PermPlan{Items: make([]Entry, 0, len(names))}
	for _, name := range names {
		e, err := stat(sc, path.Join(at, name))
		if err != nil {
			return PermPlan{}, err
		}
		if e.Kind == KindLink {
			return PermPlan{}, apperr.New(apperr.InvalidInput, "a link's permissions are those of what it points to; change that instead")
		}
		e.Path = path.Join(dir, name)
		plan.Items = append(plan.Items, e)
	}
	plan.SSH = touchesSSH(at, names)
	plan.Command, plan.Sudo = inDir(at, cmds)
	return plan, nil
}

// Perm runs command, which must be the one PlanPerm returned for req. It
// fails with FS_STALE when the plan no longer holds.
func (s *Service) Perm(ctx context.Context, serverID string, req PermRequest, command string) error {
	plan, err := s.PlanPerm(ctx, serverID, req)
	if err != nil {
		return err
	}
	if plan.Command != command {
		return apperr.New(apperr.FSStale, "the items changed since the plan was shown")
	}
	s.log.Info("perm", "server", serverID, "app", "files", "op", "perm", "items", len(req.Paths))
	return s.shell(ctx, serverID, command)
}

// Accounts lists the users and groups of serverID, sorted by name. A
// server whose accounts live elsewhere (LDAP and the like) lists what its
// files hold, which may be less than everyone.
func (s *Service) Accounts(_ context.Context, serverID string) (Accounts, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return Accounts{}, err
	}
	a, err := readAccounts(sc)
	if err != nil {
		return Accounts{}, mapErr("accounts", err)
	}
	out := Accounts{Users: []Account{}, Groups: []Account{}}
	for _, u := range a.users {
		out.Users = append(out.Users, Account{Name: u.name, ID: u.uid})
	}
	for _, g := range a.groups {
		out.Groups = append(out.Groups, Account{Name: g.name, ID: g.gid})
	}
	byName := func(x, y Account) int { return strings.Compare(x.Name, y.Name) }
	slices.SortFunc(out.Users, byName)
	slices.SortFunc(out.Groups, byName)
	return out, nil
}

// permCommands builds chmod, then chown or chgrp, for names in one folder.
func permCommands(req PermRequest, names []string) ([]shellx.Command, error) {
	if req.Mode != KeepMode && (req.Mode < 0 || req.Mode > 0o777) {
		return nil, apperr.New(apperr.InvalidInput, "the mode must be between 000 and 777")
	}
	for _, n := range []string{req.Owner, req.Group} {
		if n != "" && !accountName.MatchString(n) {
			return nil, apperr.New(apperr.InvalidInput, "not an account name")
		}
	}
	var cmds []shellx.Command
	if req.Mode != KeepMode {
		cmds = append(cmds, shellx.Cmd("chmod", append([]string{fmt.Sprintf("%03o", req.Mode), "--"}, names...)...))
	}
	// -h changes a link itself, never what it points to; links are refused
	// before this, and -h keeps it so should one appear.
	switch {
	case req.Owner != "" && req.Group != "":
		cmds = append(cmds, shellx.Cmd("chown", append([]string{"-h", req.Owner + ":" + req.Group, "--"}, names...)...))
	case req.Owner != "":
		cmds = append(cmds, shellx.Cmd("chown", append([]string{"-h", req.Owner, "--"}, names...)...))
	case req.Group != "":
		cmds = append(cmds, shellx.Cmd("chgrp", append([]string{"-h", req.Group, "--"}, names...)...))
	}
	if len(cmds) == 0 {
		return nil, apperr.New(apperr.InvalidInput, "nothing to change")
	}
	return cmds, nil
}

// inDir joins cmds into one line run in dir, and the same with sudo.
func inDir(dir string, cmds []shellx.Command) (string, string) {
	line := shellx.Cmd("cd", "--", dir).String()
	sudo := line
	for _, c := range cmds {
		line += " && " + c.String()
		sudo += " && " + shellx.Cmd("sudo", c.Args()...).String()
	}
	return line, sudo
}

// touchesSSH tells whether dir is, or is inside, a .ssh folder, or a name
// in it is one.
func touchesSSH(dir string, names []string) bool {
	if slices.Contains(strings.Split(dir, "/"), ".ssh") {
		return true
	}
	return slices.Contains(names, ".ssh")
}
