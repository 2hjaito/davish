package fs

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
)

func TestSizesLine(t *testing.T) {
	want := `export LC_ALL=C; timeout 30 du -b -l -D -x -d 1 -0 -- '/srv/my site' & p=$!; ` +
		`(trap '' PIPE; while sleep 1 >/dev/null 2>&1 && kill -0 $p 2>/dev/null; do printf '\0' 2>/dev/null || { kill $p; exit; }; done) & w=$!; ` +
		`wait $p; s=$?; kill $w 2>/dev/null; exit $s`
	if got := sizesLine("/srv/my site"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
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

func TestParseSizes(t *testing.T) {
	const denied = ": Permission denied\n"
	tests := []struct {
		name    string
		dir     string
		stdout  string
		stderr  string
		exit    int
		folders []FolderSize
		locked  []string
		partial bool
	}{
		{
			name: "exact, past the watcher's empty records", dir: "/t",
			stdout:  "\x003000\t/t/a\x00\x005000\t/t\x00",
			folders: []FolderSize{{Path: "/t/a", Size: 3000}},
		},
		{
			name: "a locked folder has no size", dir: "/t", exit: 1,
			stdout: "4096\t/t/secret\x004096\t/t\x00",
			stderr: "du: cannot read directory '/t/secret'" + denied,
			locked: []string{"/t/secret"},
		},
		{
			name: "locked with a name du spells out", dir: "/t", exit: 1,
			stdout: "4096\t/t/Bücher\x004096\t/t\x00",
			stderr: `du: cannot read directory '/t/B'$'\303\274''cher'` + denied,
			locked: []string{"/t/Bücher"},
		},
		{
			name: "something locked inside makes it at least", dir: "/t", exit: 1,
			stdout:  "3000\t/t/part\x0070\t/t/partner\x003070\t/t\x00",
			stderr:  "du: cannot read directory '/t/part/in'" + denied,
			folders: []FolderSize{{Path: "/t/part", Size: 3000, AtLeast: true}, {Path: "/t/partner", Size: 70}},
		},
		{
			name: "a file gone meanwhile takes nothing away", dir: "/t", exit: 1,
			stdout:  "3000\t/t/a\x003000\t/t\x00",
			stderr:  "du: cannot access '/t/a/tmp1': No such file or directory\n",
			folders: []FolderSize{{Path: "/t/a", Size: 3000}},
		},
		{
			name: "a complaint it cannot place doubts them all", dir: "/t", exit: 1,
			stdout:  "3000\t/t/a\x0070\t/t/b\x003070\t/t\x00",
			stderr:  "du: something new\n",
			folders: []FolderSize{{Path: "/t/a", Size: 3000, AtLeast: true}, {Path: "/t/b", Size: 70, AtLeast: true}},
		},
		{
			name: "the folder itself locked", dir: "/t", exit: 1,
			stdout: "4096\t/t\x00",
			stderr: "du: cannot read directory '/t'" + denied,
			locked: []string{"/t"},
		},
		{
			name: "time ran out", dir: "/t", exit: 124,
			stdout:  "3000\t/t/a\x00\x00",
			folders: []FolderSize{{Path: "/t/a", Size: 3000}},
			partial: true,
		},
		{
			name: "the root", dir: "/",
			stdout:  "9\t/etc\x0010\t/\x00",
			folders: []FolderSize{{Path: "/etc", Size: 9}},
		},
		{
			name: "a name with a new line forges no row", dir: "/t",
			stdout:  "4\t/t/evil\n999\t/etc\x008\t/t\x00",
			folders: []FolderSize{{Path: "/t/evil\n999\t/etc", Size: 4}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSizes(tt.dir, audit.Result{Stdout: []byte(tt.stdout), Stderr: []byte(tt.stderr), Exit: tt.exit})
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

// Alpine's du has no -0 and FreeBSD's no -b: say so rather than show nothing.
func TestParseSizesNotSupported(t *testing.T) {
	_, err := parseSizes("/t", audit.Result{Stderr: []byte("du: unrecognized option: 0\n"), Exit: 1})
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
