package users

import (
	"strings"
	"testing"
)

const sudoList = `Matching Defaults entries for hood on web:
    env_reset, mail_badpass, secure_path=/usr/local/sbin\:/usr/local/bin

User hood may run the following commands on web:
    (root) NOPASSWD: /usr/bin/systemctl restart web.service, /usr/bin/systemctl reload web.service
    (root) NOPASSWD: /usr/sbin/nginx -t
`

func TestParseCaps(t *testing.T) {
	c := ParseCaps("1003\nhood davish-users docker\nDAVISH_SUDO\n" + sudoList + "DAVISH_RC 0\n")
	if c.Root || c.Sudo != SudoSome || len(c.Commands) != 3 || c.Commands[0] != "/usr/bin/systemctl restart web.service" {
		t.Errorf("some: %+v", c)
	}
	if strings.Join(c.Groups, " ") != "hood davish-users docker" {
		t.Errorf("groups %v", c.Groups)
	}

	c = ParseCaps("1002\nsudoer sudo\nDAVISH_SUDO\nsudo: a password is required\nDAVISH_RC 1\n")
	if c.Sudo != SudoUnknown {
		t.Errorf("password: %+v", c)
	}
	// No admin group: sudo still asks for the password, but there is no rule.
	c = ParseCaps("1001\ntester docker\nDAVISH_SUDO\nsudo: a password is required\nDAVISH_RC 1\n")
	if c.Sudo != SudoNone {
		t.Errorf("password, no admin group: %+v", c)
	}
	c = ParseCaps("1001\ntester docker\nDAVISH_SUDO\nSorry, user tester may not run sudo on web.\nDAVISH_RC 1\n")
	if c.Sudo != SudoNone || len(c.Commands) != 0 {
		t.Errorf("none: %+v", c)
	}
	c = ParseCaps("1001\ntester\nDAVISH_SUDO\nsh: 1: sudo: not found\nDAVISH_RC 127\n")
	if c.Sudo != SudoNone {
		t.Errorf("no sudo: %+v", c)
	}
	c = ParseCaps("1000\nops sudo\nDAVISH_SUDO\nUser ops may run the following commands on web:\n    (ALL : ALL) NOPASSWD: ALL\nDAVISH_RC 0\n")
	if c.Sudo != SudoAll || len(c.Commands) != 0 {
		t.Errorf("nopasswd all: %+v", c)
	}
	if c := ParseCaps("1001\ntester\nDAVISH_PODMAN\nDAVISH_SUDO\nsudo: a password is required\nDAVISH_RC 1\n"); !c.Podman || c.Sudo != SudoNone {
		t.Errorf("podman: %+v", c)
	}
	c = ParseCaps("0\nroot\nDAVISH_SUDO\nDAVISH_RC 0\n")
	if !c.Root || c.Sudo != SudoAll {
		t.Errorf("root: %+v", c)
	}
	// A rule for ALL as another user is not root.
	c = ParseCaps("1000\nops\nDAVISH_SUDO\nUser ops may run the following commands on web:\n    (www-data) NOPASSWD: ALL\nDAVISH_RC 0\n")
	if c.Sudo == SudoAll {
		t.Errorf("ALL as www-data read as root: %+v", c)
	}
}
