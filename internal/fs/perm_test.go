package fs

import (
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

func TestPermCommands(t *testing.T) {
	names := []string{"a b", "-rf"}
	tests := []struct {
		req  PermRequest
		want string
	}{
		{PermRequest{Mode: 0o644}, "chmod 644 -- 'a b' -rf"},
		{PermRequest{Mode: 0o7}, "chmod 007 -- 'a b' -rf"},
		{PermRequest{Mode: KeepMode, Owner: "www-data"}, "chown -h www-data -- 'a b' -rf"},
		{PermRequest{Mode: KeepMode, Group: "adm"}, "chgrp -h adm -- 'a b' -rf"},
		{PermRequest{Mode: 0o600, Owner: "ann", Group: "ann"}, "chmod 600 -- 'a b' -rf | chown -h ann:ann -- 'a b' -rf"},
	}
	for _, tt := range tests {
		cmds, err := permCommands(tt.req, names)
		if err != nil {
			t.Fatalf("%+v: %v", tt.req, err)
		}
		got := make([]string, len(cmds))
		for i, c := range cmds {
			got[i] = c.String()
		}
		if s := strings.Join(got, " | "); s != tt.want {
			t.Errorf("%+v: %q, want %q", tt.req, s, tt.want)
		}
	}
}

func TestPermCommandsRefuse(t *testing.T) {
	for _, req := range []PermRequest{
		{Mode: KeepMode},
		{Mode: 0o1777},
		{Mode: -2},
		{Mode: KeepMode, Owner: "-R"},
		{Mode: KeepMode, Owner: "root:root"},
		{Mode: KeepMode, Group: "a b"},
		{Mode: KeepMode, Owner: "x;rm"},
	} {
		if _, err := permCommands(req, []string{"f"}); err == nil {
			t.Errorf("%+v accepted", req)
		} else if ae := (*apperr.Error)(nil); !errors.As(err, &ae) || ae.Code != apperr.InvalidInput {
			t.Errorf("%+v: %v", req, err)
		}
	}
}

func TestPermInDir(t *testing.T) {
	cmds, _ := permCommands(PermRequest{Mode: 0o640, Group: "adm"}, []string{"x"})
	line, sudo := inDir("/srv/my site", cmds)
	if want := shellx.Cmd("cd", "--", "/srv/my site").String() + " && chmod 640 -- x && chgrp -h adm -- x"; line != want {
		t.Errorf("line = %q", line)
	}
	if want := "cd -- '/srv/my site' && sudo chmod 640 -- x && sudo chgrp -h adm -- x"; sudo != want {
		t.Errorf("sudo = %q", sudo)
	}
}

func TestTouchesSSH(t *testing.T) {
	for _, tt := range []struct {
		dir   string
		names []string
		want  bool
	}{
		{"/home/ann", []string{".ssh"}, true},
		{"/home/ann/.ssh", []string{"authorized_keys"}, true},
		{"/home/ann/.ssh/keys", []string{"x"}, true},
		{"/home/ann", []string{".sshrc", "notes"}, false},
		{"/srv/x.ssh", []string{"a"}, false},
	} {
		if got := touchesSSH(tt.dir, tt.names); got != tt.want {
			t.Errorf("%s %v = %v", tt.dir, tt.names, got)
		}
	}
}
