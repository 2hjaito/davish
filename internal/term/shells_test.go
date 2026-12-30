package term

import (
	"reflect"
	"runtime"
	"testing"
	"unicode/utf16"
)

func TestEtcShells(t *testing.T) {
	got := etcShells("# /etc/shells: valid login shells\n/bin/sh\n\n/bin/bash\n/usr/bin/bash\n/usr/sbin/nologin\n/bin/false\n/bin/bash\nrelative/zsh\n  /bin/zsh  \n")
	want := []string{"/bin/sh", "/bin/bash", "/usr/bin/bash", "/bin/zsh"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("etcShells = %v, want %v", got, want)
	}
}

func utf16le(s string, bom bool) []byte {
	var b []byte
	if bom {
		b = append(b, 0xff, 0xfe)
	}
	for _, r := range utf16.Encode([]rune(s)) {
		b = append(b, byte(r&0xff), byte(r>>8)) //nolint:gosec // the two bytes of one UTF-16 unit
	}
	return b
}

func TestWSLDistros(t *testing.T) {
	want := []string{"Ubuntu-24.04", "docker-desktop"}
	for _, in := range [][]byte{
		utf16le("Ubuntu-24.04\r\ndocker-desktop\r\n", false),
		utf16le("Ubuntu-24.04\r\ndocker-desktop\r\n", true),
		[]byte("Ubuntu-24.04\ndocker-desktop\n"),
	} {
		if got := wslDistros(in); !reflect.DeepEqual(got, want) {
			t.Errorf("wslDistros(%q) = %v", in, got)
		}
	}
	// A line that is not a plain name never reaches a command line.
	if got := wslDistros([]byte("Ubuntu\n\"evil\" & calc\n-d x\n")); !reflect.DeepEqual(got, []string{"Ubuntu"}) {
		t.Fatalf("odd names kept: %v", got)
	}
}

func TestListShellsDefaultFirst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Windows list depends on what is installed")
	}
	cs := listShells()
	if len(cs) == 0 || !cs[0].Default {
		t.Fatalf("no default first: %+v", cs)
	}
	seen := map[string]bool{}
	for i, c := range cs {
		if i > 0 && c.Default {
			t.Errorf("%s is a second default", c.ID)
		}
		if seen[c.ID] {
			t.Errorf("%s listed twice", c.ID)
		}
		seen[c.ID] = true
	}
}

func TestStartLocalShellRefusesUnknown(t *testing.T) {
	s := &Service{}
	if _, err := s.StartLocalShell(80, 24, false, "/tmp/not-a-shell"); err == nil {
		t.Fatal("a shell the computer does not list was started")
	}
}
