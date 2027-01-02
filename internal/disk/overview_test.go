package disk

import (
	"strings"
	"testing"
)

func TestOverviewLineQuotesMount(t *testing.T) {
	line := overviewLine("/mnt/it's $(reboot)")
	for _, want := range []string{
		`if sudo -n true 2>/dev/null; then printf 'as:root\0'; sudo -n sh -c '`,
		` sh '/mnt/it'\''s $(reboot)'; else printf 'as:user\0'; sh -c '`,
	} {
		if !strings.Contains(line, want) {
			t.Errorf("line lacks %q", want)
		}
	}
}

// nul joins records the way the script prints them.
func nul(records ...string) []byte {
	return []byte(strings.Join(records, "\x00") + "\x00")
}

func TestParseOverview(t *testing.T) {
	out := nul(
		"as:root",
		"--df--",
		"Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda1 10485760 9437184 1048576 90% /",
		"--du--",
		"6291456\t/var",
		"5242880\t/var/lib",
		"512\t/var/tiny",
		"1048576\t/home",
		"7340032\t/",
		"exit:1",
		"--duerr--",
		"du: cannot read directory '/var/lib/docker/overlay2/x': Permission denied\ndu: cannot open directory '/root': Permission denied\n",
		"--files--",
		"2147483648\t/var/lib/mysql/ibdata1",
		"104857600\t/home/me/a b.tar",
		"--deleted--",
		"536870912\t812\tnode\t/var/log/app.log (deleted)",
		"bad record",
	)
	o := parseOverview(out, "/")
	if !o.Root || o.Partial || o.Measured != 7340032<<10 || o.Mount.Used != 9437184<<10 {
		t.Fatalf("overview = %+v", o)
	}
	if len(o.Dirs) != 3 || o.Dirs[0].Path != "/var" || o.Dirs[2].Path != "/home" {
		t.Errorf("dirs = %+v", o.Dirs)
	}
	if len(o.Files) != 2 || o.Files[1].Path != "/home/me/a b.tar" {
		t.Errorf("files = %+v", o.Files)
	}
	if len(o.Unreadable) != 2 || o.Unreadable[0] != "/var/lib/docker/overlay2/x" || o.Unreadable[1] != "/root" {
		t.Errorf("unreadable = %q", o.Unreadable)
	}
	want := DeletedFile{Path: "/var/log/app.log", Size: 536870912, PID: 812, Command: "node"}
	if len(o.Deleted) != 1 || o.Deleted[0] != want {
		t.Errorf("deleted = %+v", o.Deleted)
	}
	// 9 GiB used - 7 GiB measured - 512 MiB held open.
	if o.Unmeasured != (9437184-7340032)<<10-536870912 {
		t.Errorf("unmeasured = %d", o.Unmeasured)
	}
}

// A file named with new lines, one of them a section name and a forged
// entry, must stay one name in one entry.
func TestParseOverviewKeepsANameWithNewLinesWhole(t *testing.T) {
	name := "/srv/x\n--files--\n9999999999999\t/etc/shadow"
	out := nul("as:user", "--du--", "100\t/srv", "--files--", "104857600\t"+name, "exit:0")
	o := parseOverview(out, "/srv")
	if len(o.Files) != 1 || o.Files[0].Path != name || o.Files[0].Size != 104857600 {
		t.Errorf("files = %+v", o.Files)
	}
	out = nul("as:user", "--du--", "100\t/srv", "5242880\t/srv/y\n--files--\n9999999999999\t/etc/shadow", "exit:0")
	o = parseOverview(out, "/srv")
	if len(o.Files) != 0 || len(o.Dirs) != 1 {
		t.Errorf("a name forged a section: files %+v, dirs %+v", o.Files, o.Dirs)
	}
}

func TestParseOverviewTimeoutAndEmpty(t *testing.T) {
	o := parseOverview(nul("as:user", "--du--", "100\t/srv", "exit:124"), "/srv")
	if o.Root || !o.Partial || o.Measured != 100<<10 || o.Unmeasured != 0 {
		t.Errorf("overview = %+v", o)
	}
	if o.Dirs == nil || o.Files == nil || o.Unreadable == nil || o.Deleted == nil {
		t.Error("lists must be empty, not nil, for the frontend")
	}
}

// A shell that greets its caller writes to the same stdout as the script. A
// greeting has no NUL of its own, so it arrives glued to the front of the
// first record; it must not cost the measurement that follows (#705).
func TestParseOverviewIgnoresAGreetingBeforeTheRecords(t *testing.T) {
	out := []byte("Welcome to Ubuntu 24.04 LTS\n" + string(nul(
		"as:root",
		"--df--", "Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda1 10485760 9437184 1048576 90% /",
		"--du--", "4194304\t/usr", "9437184\t/", "exit:0",
	)))
	o := parseOverview(out, "/")
	if !o.Root || o.Measured != 9437184<<10 || len(o.Dirs) != 1 || o.Mount.Used != 9437184<<10 {
		t.Errorf("overview = %+v; the greeting cost the measurement", o)
	}
}

// A stream cut in the middle of a record — the process was killed, the pipe
// broke — keeps every whole record and drops the half one, which would
// otherwise name a folder with a truncated path (#705).
func TestParseOverviewDropsAHalfWrittenRecord(t *testing.T) {
	out := append(nul("as:user", "--du--", "1048576\t/", "5242880\t/srv/data", "exit:0"), []byte("512\t/srv/ho")...)
	o := parseOverview(out, "/")
	if o.Measured != 1048576<<10 || len(o.Dirs) != 1 || o.Dirs[0].Path != "/srv/data" {
		t.Errorf("overview = %+v; want the whole records only", o)
	}
	if len(o.Dirs) > 0 && o.Dirs[0].Path == "/srv/ho" {
		t.Error("a half-written record became a folder")
	}
}
