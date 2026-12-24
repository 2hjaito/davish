package fs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
)

func TestSizesLineQuotesTheFolder(t *testing.T) {
	if got := sizesLine("/srv/it's; rm x"); !strings.Contains(got, ` sh '/srv/it'\''s; rm x' & p=$!; `) {
		t.Errorf("line = %s", got)
	}
}

// du quotes a name the way a shell would, and in the C locale spells out
// every byte that is not ASCII.
func TestQuotedPath(t *testing.T) {
	const rest = ": Permission denied"
	tests := []struct {
		name, in, want string
	}{
		{"plain", `'/t/secret'`, "/t/secret"},
		{"apostrophe", `"/t/it's"`, "/t/it's"},
		{"bytes past ASCII", `'/t/B'$'\303\274''cher'`, "/t/Bücher"},
		{"new line", `'/t/new'$'\n''line'`, "/t/new\nline"},
		{"apostrophe and quote", `'/t/a'\''b"c'`, `/t/a'b"c`},
		{"backslash", `'/t/a\b'`, `/t/a\b`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, left, ok := quotedPath(tt.in + rest)
			if !ok || got != tt.want || left != rest {
				t.Errorf("quotedPath = %q, %q, %v; want %q, %q", got, left, ok, tt.want, rest)
			}
		})
	}
	for _, in := range []string{"/t/bare" + rest, "'/t/open", `"/t/open`, `$'/t/open`, ""} {
		if got, _, ok := quotedPath(in); ok {
			t.Errorf("quotedPath(%q) = %q; want it refused", in, got)
		}
	}
}

// answer is what sizesLine's script prints for /t on ext4, on a server with
// nothing mounted below it, unless the test says otherwise.
type answer struct {
	real, fstype, mounts string
	du                   string
	// after follows du: the btrfs subvolumes, then "end".
	after string
}

func (a answer) stdout() []byte {
	if a.real == "" {
		a.real = "/t"
	}
	if a.fstype == "" {
		a.fstype = "ext2/ext3"
	}
	if a.mounts == "" {
		a.mounts = "22 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw\n"
	}
	return []byte(a.real + "\x00" + a.fstype + "\x00" + a.mounts + "\x00" + a.du + a.after)
}

func TestParseSizes(t *testing.T) {
	const denied = ": Permission denied\n"
	const end = "\x00end\x00"
	const root = "22 1 8:1 / / rw - ext4 /dev/sda1 rw\n"
	tests := []struct {
		name    string
		dir     string // /t when empty
		out     answer
		stderr  string
		exit    int
		folders []FolderSize
		locked  []string
		partial bool
	}{
		{
			name:    "exact",
			out:     answer{du: "3000\t/t/a\n5000\t/t\n", after: end},
			folders: []FolderSize{{Path: "/t/a", Size: 3000}},
		},
		{
			name:   "a locked folder has no size",
			out:    answer{du: "4096\t/t/secret\n4096\t/t\n", after: end},
			stderr: "\x00du: cannot read directory '/t/secret'" + denied, exit: 1,
			locked: []string{"/t/secret"},
		},
		{
			name:   "the watcher writing into the middle of a message",
			out:    answer{du: "4096\t/t/secret\n4096\t/t\n", after: end},
			stderr: "du: cannot read direc\x00tory '/t/sec\x00ret'" + denied, exit: 1,
			locked: []string{"/t/secret"},
		},
		{
			name:   "locked with a name du spells out",
			out:    answer{du: "4096\t/t/Bücher\n4096\t/t\n", after: end},
			stderr: `du: cannot read directory '/t/B'$'\303\274''cher'` + denied, exit: 1,
			locked: []string{"/t/Bücher"},
		},
		{
			name:   "locked, quoted as coreutils before 8.25 did",
			out:    answer{du: "4096\t/t/Bücher\n4096\t/t/it's\n4096\t/t\n", after: end},
			stderr: `du: cannot read directory '/t/B\303\274cher'` + denied + `du: cannot read directory '/t/it\'s'` + denied, exit: 1,
			locked: []string{"/t/Bücher", "/t/it's"},
		},
		{
			name:   "a real backslash in a name",
			out:    answer{du: "4096\t/t/a\\303\n4096\t/t\n", after: end},
			stderr: `du: cannot read directory '/t/a\303'` + denied, exit: 1,
			locked: []string{`/t/a\303`},
		},
		{
			name:   "something locked inside makes it at least",
			out:    answer{du: "3000\t/t/part\n70\t/t/partner\n3070\t/t\n", after: end},
			stderr: "du: cannot read directory '/t/part/in'" + denied, exit: 1,
			folders: []FolderSize{{Path: "/t/part", Size: 3000, AtLeast: true}, {Path: "/t/partner", Size: 70}},
		},
		{
			name:   "a file gone meanwhile takes nothing away",
			out:    answer{du: "3000\t/t/a\n3000\t/t\n", after: end},
			stderr: "du: cannot access '/t/a/tmp1': No such file or directory\n", exit: 1,
			folders: []FolderSize{{Path: "/t/a", Size: 3000}},
		},
		{
			name:   "a complaint it cannot place doubts them all",
			out:    answer{du: "3000\t/t/a\n70\t/t/b\n3070\t/t\n", after: end},
			stderr: "du: something new\n", exit: 1,
			folders: []FolderSize{{Path: "/t/a", Size: 3000, AtLeast: true}, {Path: "/t/b", Size: 70, AtLeast: true}},
		},
		{
			name:   "a name it cannot match doubts them all",
			out:    answer{du: "3000\t/t/a\n3000\t/t\n", after: end},
			stderr: `du: cannot read directory '/t/\qa'` + denied, exit: 1,
			folders: []FolderSize{{Path: "/t/a", Size: 3000, AtLeast: true}},
		},
		{
			name:   "the folder itself locked",
			out:    answer{du: "4096\t/t\n", after: end},
			stderr: "du: cannot read directory '/t'" + denied, exit: 1,
			locked: []string{"/t"},
		},
		{
			// Listed as root, measured as the user, who cannot even reach it.
			name:   "the folder below a locked one",
			out:    answer{after: end},
			stderr: "du: cannot access '/t'" + denied, exit: 1,
			locked: []string{"/t"},
		},
		{
			name:    "time ran out, in the middle of a row",
			out:     answer{du: "3000\t/t/a\n40"},
			exit:    124,
			folders: []FolderSize{{Path: "/t/a", Size: 3000}},
			partial: true,
		},
		{
			name: "the root", dir: "/",
			out:     answer{real: "/", du: "9\t/etc\n10\t/\n", after: end},
			folders: []FolderSize{{Path: "/etc", Size: 9}},
		},
		{
			name:    "a new line in a name forges no row",
			out:     answer{du: "4\t/t/evil\n999\tetc\n8\t/t/b\n12\t/t\n", after: end},
			folders: []FolderSize{{Path: "/t/evil\n999\tetc", Size: 4}, {Path: "/t/b", Size: 8}},
		},
		{
			name: "a disk mounted inside is not counted",
			out: answer{
				mounts: root + "40 22 8:17 / /t/mnt/backup rw - ext4 /dev/sdb1 rw\n41 22 8:18 / /t/with\\040space/x rw - ext4 /dev/sdc1 rw\n",
				du:     "0\t/t/mnt\n5\t/t/with space\n7\t/t/mn\n12\t/t\n", after: end,
			},
			folders: []FolderSize{
				{Path: "/t/mnt", AtLeast: true},
				{Path: "/t/with space", Size: 5, AtLeast: true},
				{Path: "/t/mn", Size: 7},
			},
		},
		{
			// The kernel names mounts by their real path, du by the one given.
			name: "a disk mounted inside a folder opened through a link", dir: "/lnk",
			out: answer{
				real: "/data/t", mounts: root + "40 22 8:17 / /data/t/mnt/backup rw - ext4 /dev/sdb1 rw\n",
				du: "0\t/lnk/mnt\n0\t/lnk\n", after: end,
			},
			folders: []FolderSize{{Path: "/lnk/mnt", AtLeast: true}},
		},
		{
			name:    "no list of mounts doubts them all",
			out:     answer{mounts: "\n", du: "3\t/t/a\n3\t/t\n", after: end},
			folders: []FolderSize{{Path: "/t/a", Size: 3, AtLeast: true}},
		},
		{
			name:    "a btrfs subvolume inside is not counted",
			out:     answer{fstype: "btrfs", du: "0\t/t/data\n3\t/t/plain\n3\t/t\n", after: "\x00/t/data/nested" + end},
			folders: []FolderSize{{Path: "/t/data", AtLeast: true}, {Path: "/t/plain", Size: 3}},
		},
		{
			name:    "time ran out before the subvolumes were known",
			out:     answer{fstype: "btrfs", du: "3\t/t/plain\n3\t/t\n", after: "\x00"},
			exit:    124,
			folders: []FolderSize{{Path: "/t/plain", Size: 3, AtLeast: true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tt.dir
			if dir == "" {
				dir = "/t"
			}
			got, err := parseSizes(dir, audit.Result{Stdout: tt.out.stdout(), Stderr: []byte(tt.stderr), Exit: tt.exit})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Folders, tt.folders) {
				t.Errorf("folders = %+v; want %+v", got.Folders, tt.folders)
			}
			if !slices.Equal(got.Locked, tt.locked) {
				t.Errorf("locked = %q; want %q", got.Locked, tt.locked)
			}
			if got.Partial != tt.partial {
				t.Errorf("partial = %v; want %v", got.Partial, tt.partial)
			}
			// A nil slice reaches the frontend as null.
			if got.Folders == nil || got.Locked == nil {
				t.Error("a list is nil")
			}
		})
	}
}

// Alpine's du has no -D and FreeBSD's no -b: say so rather than show nothing.
func TestParseSizesNotSupported(t *testing.T) {
	_, err := parseSizes("/t", audit.Result{Stdout: answer{after: "\x00end\x00"}.stdout(), Stderr: []byte("du: unrecognized option: D\n"), Exit: 1})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CmdFailed {
		t.Errorf("err = %v; want %s", err, apperr.CmdFailed)
	}
}

func TestFolderSizesRefusesARelativePath(t *testing.T) {
	run := &recRun{}
	if _, err := New(nil, run, nil).FolderSizes(t.Context(), "srv", "srv/app", ""); err == nil {
		t.Error("no error")
	}
	if len(run.lines) != 0 {
		t.Errorf("ran %q", run.lines)
	}
}

func TestCancelFolderSizes(t *testing.T) {
	run := blockingRunner{started: make(chan struct{})}
	s := New(nil, run, nil)
	done := make(chan error, 1)
	go func() {
		_, err := s.FolderSizes(context.Background(), "srv", "/srv", "tok")
		done <- err
	}()
	<-run.started
	s.CancelSearch("tok")
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v; want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("measuring did not stop")
	}
	s.mu.Lock()
	left := len(s.searches)
	s.mu.Unlock()
	if left != 0 {
		t.Errorf("%d measurements still tracked", left)
	}
}
