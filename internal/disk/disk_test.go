package disk

import (
	"strings"
	"testing"
)

func TestParseDU(t *testing.T) {
	out := "4\t/var/empty\x002048\t/var/log\x001048576\t/var/lib\x001052680\t/var\x00exit:124\x00"
	u := parseDU([]byte(out), "/var")
	if u.Size != 1052680<<10 || !u.Partial {
		t.Fatalf("usage = %+v", u)
	}
	want := []string{"/var/lib", "/var/log", "/var/empty"}
	for i, e := range u.Entries {
		if e.Path != want[i] {
			t.Errorf("entry %d = %s, want %s", i, e.Path, want[i])
		}
	}
	if parseDU([]byte("8\t/\x00exit:1\x00"), "/").Partial {
		t.Error("a permission error is not a timeout")
	}
}

func TestUsageLine(t *testing.T) {
	got := usageLine("/srv/my site")
	// The folder reaches the script as an argument, quoted, never as part of
	// the script; du's own messages go to a file and come back as a section.
	if !strings.HasPrefix(got, "sh -c ") || !strings.HasSuffix(got, " sh '/srv/my site'") {
		t.Fatalf("line = %s", got)
	}
	for _, want := range []string{"timeout 30 du -x -d 1 -k -0", "--duerr--", "2>\"$e\""} {
		if !strings.Contains(got, want) {
			t.Errorf("line is missing %q: %s", want, got)
		}
	}
}

// A folder du could not enter is named, not drawn empty (#679).
func TestParseDUNamesUnreadable(t *testing.T) {
	out := "2048	/srv/logs\x00exit:1\x00--duerr--\x00" +
		"du: cannot read directory '/srv/private': Permission denied\n" +
		"du: cannot read directory '/srv/keys with space': Permission denied\x00"
	u := parseDU([]byte(out), "/srv")
	if u.Partial {
		t.Error("a permission error is not a timeout")
	}
	if len(u.Unreadable) != 2 || u.Unreadable[1] != "/srv/keys with space" {
		t.Fatalf("unreadable = %v", u.Unreadable)
	}
	// Nothing unreadable is an empty list, never nil: the map iterates it.
	if u := parseDU([]byte("8	/\x00exit:0\x00--duerr--\x00\x00"), "/"); u.Unreadable == nil {
		t.Error("unreadable is nil")
	}
}

func TestParseDF(t *testing.T) {
	out := "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda1 1000 600 400 60% /\n/dev/sdb1 2000 100 1900 5% /mnt/my data\n"
	ms := parseDF([]byte(out))
	if len(ms) != 2 || ms[1].Path != "/mnt/my data" || ms[0].Used != 600<<10 {
		t.Fatalf("mounts = %+v", ms)
	}
}

func TestParseCleanups(t *testing.T) {
	out := `1000
--docker--
Images	1.5GB (60%)
Containers	0B (0%)
Local Volumes	2GB (40%)
Build Cache	500MB
--docker-dangling--
300MB
20MB
--home-cache--
4096	/home/me/.cache
--npm--
--journal--
Archived and active journals take up 1.6G in the file system.
--logs--
52428800 37
--docker-logs--
2147483648 3
--coredumps--
0 0
--tmp--
1048576 2
--apt--
204800	/var/cache/apt/archives
--dnf--
--snap--
512000	total
`
	cs := parseCleanups([]byte(out))
	got := map[string]Cleanup{}
	for _, c := range cs {
		got[c.ID] = c
	}
	// The plain prune takes only dangling images; prune -a is the risky row.
	if c := got["docker-images"]; c.Bytes != 320_000_000 || c.Count != 2 || c.Danger || c.Command != "docker image prune -f" {
		t.Errorf("docker images = %+v", c)
	}
	if c := got["docker-images-all"]; c.Bytes != 1_500_000_000 || !c.Danger || c.Command != "docker image prune -a -f" || !c.Listable {
		t.Errorf("docker images -a = %+v", c)
	}
	if _, ok := got["docker-containers"]; ok {
		t.Error("containers listed with nothing to free")
	}
	if c := got["docker-volumes"]; c.Bytes != 2_000_000_000 || !c.Danger {
		t.Errorf("docker volumes = %+v", c)
	}
	if c := got["docker-cache"]; c.Bytes != 500_000_000 || c.Danger {
		t.Errorf("docker cache = %+v", c)
	}
	if c := got["docker-logs"]; c.Bytes != 2147483648 || c.Count != 3 || !c.Root {
		t.Errorf("docker logs = %+v", c)
	}
	if j := got["journal"]; j.Bytes != parseSize("1.6G")-journalKeep || j.Bytes < 1<<30 || !j.Root || j.SudoCommand != "sudo journalctl --vacuum-size=500M" {
		t.Errorf("journal = %+v", j)
	}
	if l := got["logs"]; l.Bytes != 52428800 || l.Count != 37 {
		t.Errorf("logs = %+v", l)
	}
	if c := got["home-cache"]; c.Bytes != 4096<<10 || c.Root || !c.Danger || len(c.Keeps) == 0 {
		t.Errorf("home cache = %+v", c)
	}
	if c := got["snap"]; c.Bytes != 512000<<10 || !c.Root || !strings.HasPrefix(c.SudoCommand, "sudo sh -c 'snap list --all | awk ") {
		t.Errorf("snap = %+v", c)
	}
	if got["apt"].Bytes != 204800<<10 || got["tmp"].Count != 2 {
		t.Errorf("apt = %+v, tmp = %+v", got["apt"], got["tmp"])
	}
	for _, id := range []string{"dnf", "npm", "coredumps"} {
		if _, ok := got[id]; ok {
			t.Errorf("%s listed with nothing to free", id)
		}
	}
	if cs[0].ID != "docker-logs" {
		t.Errorf("not largest first: %+v", cs)
	}
	// As root nothing needs sudo.
	for _, c := range parseCleanups([]byte("0\n--logs--\n100 1\n")) {
		if c.Root {
			t.Errorf("%s needs root for root", c.ID)
		}
	}
}

func TestEveryCleanupHasACommand(t *testing.T) {
	for _, id := range rootCleanups {
		if commands[id] == "" {
			t.Errorf("%s has no command", id)
		}
	}
	if !strings.Contains(probeLine, "sudo -n sh -c '") {
		t.Error("system probe does not try sudo -n")
	}
}

func TestCleanRefusesOtherCommand(t *testing.T) {
	s := New(nil, nil)
	if err := s.Clean(t.Context(), "x", "docker", "rm -rf /"); err == nil {
		t.Fatal("ran a command that was not confirmed")
	}
}

// A folder named with a new line used to read as two lines of du's output:
// the second, written by the folder's owner, was an entry with a size and a
// path of their choosing at the top of the list.
func TestParseDUIgnoresANameWithANewLine(t *testing.T) {
	forged := "evil\n9999999999\t/etc/passwd"
	out := "4\t/srv/" + forged + "\x002048\t/srv/log\x008\t/srv\x00exit:0\x00"
	u := parseDU([]byte(out), "/srv")
	if len(u.Entries) != 2 {
		t.Fatalf("entries = %+v", u.Entries)
	}
	for _, e := range u.Entries {
		if e.Path == "/etc/passwd" || e.Size == 9999999999<<10 {
			t.Errorf("forged entry: %+v", e)
		}
	}
	if u.Entries[1].Path != "/srv/"+forged {
		t.Errorf("the real name was not kept whole: %q", u.Entries[1].Path)
	}
}

// TestSmallVolumePruneIsHidden: a few MB do not earn a row that loses data
// for good (#680).
func TestSmallVolumePruneIsHidden(t *testing.T) {
	for _, c := range parseCleanups([]byte("1000\n--docker--\nLocal Volumes\t40.26MB (0%)\n")) {
		if c.ID == "docker-volumes" {
			t.Errorf("volumes offered for 40 MB: %+v", c)
		}
	}
}
