//go:build darwin && !ios

package transfer

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/sys/unix"
)

// memSFTP is an SFTP client on an in-memory server holding a file and a
// folder with a file and a subfolder.
func memSFTP(t *testing.T) *sftp.Client {
	t.Helper()
	c := memClient(t)
	put(t, c, []string{"/Tool.app", "/Tool.app/Contents"}, []string{"/run.command", "/Tool.app/Contents/tool"})
	return c
}

var quarantineValue = regexp.MustCompile(`^0081;[0-9a-f]{8};Davish;$`)

// Every file and folder a download writes carries the mark Gatekeeper
// looks for before it opens something from the internet.
func TestDownloadIsQuarantined(t *testing.T) {
	sc := memSFTP(t)
	dir := t.TempDir()
	s, err := New(memConns{sc}, &progressLog{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{DownloadDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	m := newMeter(context.Background(), "j", &progressLog{}, time.Hour)
	for _, remote := range []string{"/run.command", "/Tool.app"} {
		_, run, err := s.downloadJob(sc, "srv", remote)
		if err != nil {
			t.Fatal(err)
		}
		if err := run(context.Background(), m); err != nil {
			t.Fatalf("download %s: %v", remote, err)
		}
	}
	// macOS sets the mark only on a file the owner may write.
	// The in-memory server reports every file as 0644, so the read-only one
	// comes from a server on a real folder.
	disk := localSFTP(t)
	ro := filepath.Join(t.TempDir(), "read-only")
	if err := os.WriteFile(ro, []byte("x"), 0o444); err != nil { //nolint:gosec // the mode is what this test is about
		t.Fatal(err)
	}
	if err := s.getFile(context.Background(), disk, ro, filepath.Join(dir, "read-only.txt"), mustSFTPInfo(t, disk, ro), m); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"run.command", "Tool.app", "Tool.app/Contents", "Tool.app/Contents/tool", "read-only.txt"} {
		p := filepath.Join(dir, rel)
		fi, err := os.Lstat(p)
		if err != nil {
			t.Fatal(err)
		}
		// A file the server keeps read-only stays read-only.
		if rel == "read-only.txt" && fi.Mode().Perm()&0o222 != 0 {
			t.Errorf("%s: mode %v", rel, fi.Mode())
		}
		buf := make([]byte, 256)
		n, err := unix.Getxattr(p, "com.apple.quarantine", buf)
		if err != nil {
			t.Errorf("%s: no quarantine mark: %v", rel, err)
			continue
		}
		if v := string(buf[:n]); !quarantineValue.MatchString(v) {
			t.Errorf("%s: quarantine = %q", rel, v)
		}
	}
}

// A file or volume that refuses the mark does not fail the download, as
// browsers keep such a file too; the refusal is logged. A volume with no
// extended attributes at all (ENOTSUP) is not worth a line.
func TestQuarantineRefusedIsLoggedNotFatal(t *testing.T) {
	for _, tc := range []struct {
		err    error
		logged bool
	}{{unix.EPERM, true}, {unix.ENOTSUP, false}} {
		old := setxattr
		setxattr = func(string, string, []byte, int) error { return tc.err }
		sc := memSFTP(t)
		dir := t.TempDir()
		var log bytes.Buffer
		s, err := New(memConns{sc}, &progressLog{}, slog.New(slog.NewTextHandler(&log, nil)), Options{DownloadDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		m := newMeter(context.Background(), "j", &progressLog{}, time.Hour)
		for _, remote := range []string{"/run.command", "/Tool.app"} {
			_, run, err := s.downloadJob(sc, "srv", remote)
			if err == nil {
				err = run(context.Background(), m)
			}
			if err != nil {
				t.Errorf("%v: download %s: %v", tc.err, remote, err)
			}
		}
		setxattr = old
		for _, rel := range []string{"run.command", "Tool.app/Contents/tool"} {
			if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
				t.Errorf("%v: %s not kept: %v", tc.err, rel, err)
			}
		}
		if got := strings.Contains(log.String(), "quarantine"); got != tc.logged {
			t.Errorf("%v: logged = %v; want %v:\n%s", tc.err, got, tc.logged, log.String())
		}
	}
}
