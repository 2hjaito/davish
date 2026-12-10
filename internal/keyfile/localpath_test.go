package keyfile

import (
	"runtime"
	"testing"
)

// Windows opens a path that names another machine there, sending the
// login hash; only a path on a drive letter of this computer is local.
func TestLocalOnWindows(t *testing.T) {
	local := func() string { return `C:\Users\me` }
	share := func() string { return `\\host\share\dir` }
	for _, tt := range []struct {
		path string
		wd   func() string
		want bool
	}{
		{`C:\Users\me\.ssh\id_ed25519`, share, true},
		{`c:/Users/me/key`, share, true},
		{`C:key`, share, true},
		{`\\?\C:\Users\me\key`, share, true},
		{`\\.\C:\Users\me\key`, share, true},
		{`//?/C:/Users/me/key`, share, true},
		{`key`, local, true},
		{`.ssh\key`, local, true},
		{`\Users\me\key`, local, true},

		{`key`, share, false},
		{`\Users\me\key`, share, false},
		{`key`, func() string { return "" }, false},
		{`\\host\share\key`, local, false},
		{`//host/share/key`, local, false},
		{`\/host\share\key`, local, false},
		{`\\?\UNC\host\share\key`, local, false},
		{`\\.\UNC\host\share\key`, local, false},
		{`\??\UNC\host\share\key`, local, false},
		{`/??/UNC/host/share/key`, local, false},
		{`\??\C:\Users\me\key`, local, false},
		{`\\?\GLOBALROOT\Device\Mup\host\share\key`, local, false},
		{`\\?\Volume{0b1c2d3e-0000-0000-0000-000000000000}\key`, local, false},
		{`\\.\pipe\openssh-ssh-agent`, local, false},
		{`\\.\C:\..\UNC\host\share\key`, local, false},
		{`//?/C:/../UNC/host/share/key`, local, false},
		{`\\?\C:x\key`, local, false},
		{`1:\key`, local, false},
	} {
		if got := localOnWindows(tt.path, tt.wd); got != tt.want {
			t.Errorf("localOnWindows(%q, %q) = %v; want %v", tt.path, tt.wd(), got, tt.want)
		}
	}
}

func TestIsLocalPathElsewhere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("TestLocalOnWindows covers Windows")
	}
	for p, want := range map[string]bool{
		"/home/me/.ssh/id_ed25519": true,
		"key":                      true,
		`.ssh\key`:                 true,
		"//host/share/key":         false,
		`\\host\share\key`:         false,
		`/\host\share\key`:         false,
	} {
		if got := IsLocalPath(p); got != want {
			t.Errorf("IsLocalPath(%q) = %v; want %v", p, got, want)
		}
	}
}
