package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
)

type memConns struct{ c *sftp.Client }

func (m memConns) SFTP(string) (*sftp.Client, error) { return m.c, nil }

// memClient is an SFTP client on an empty in-memory server of its own.
func memClient(t *testing.T) *sftp.Client {
	t.Helper()
	a, b := net.Pipe()
	srv := sftp.NewRequestServer(a, sftp.InMemHandler())
	go func() { _ = srv.Serve() }()
	c, err := sftp.NewClientPipe(b, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(); _ = srv.Close() })
	return c
}

// put makes the folders, then the files, on c.
func put(t *testing.T, c *sftp.Client, dirs, files []string) {
	t.Helper()
	for _, d := range dirs {
		if err := c.Mkdir(d); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range files {
		f, err := c.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func testService(t *testing.T, c *sftp.Client) *Service {
	t.Helper()
	s, err := New(memConns{c}, &progressLog{}, slog.New(slog.NewTextHandler(io.Discard, nil)), Options{DownloadDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func testMeter() *meter { return newMeter(context.Background(), "j", &progressLog{}, time.Hour) }

// The refusal says which name it is, escaped so a control in it shows.
func TestUnsafeNameSaysWhich(t *testing.T) {
	for _, name := range []string{"..", `a\b`, "invoice\u202Etxt.exe"} {
		err := safeName(name)
		var ae *apperr.Error
		if !errors.As(err, &ae) || !strings.Contains(ae.Message, fmt.Sprintf("%q", name)) {
			t.Errorf("safeName(%+q) = %v; want the name in it", name, err)
		}
	}
}

// A folder download names the entry it refuses.
func TestDownloadNamesTheUnsafeEntry(t *testing.T) {
	sc := memClient(t)
	bad := "x\u202Etxt.exe"
	put(t, sc, []string{"/d"}, []string{"/d/ok", "/d/" + bad})
	_, run, err := testService(t, sc).downloadJob(sc, "srv", "/d")
	if err != nil {
		t.Fatal(err)
	}
	err = run(context.Background(), testMeter())
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.InvalidInput || !strings.Contains(ae.Message, fmt.Sprintf("%q", bad)) {
		t.Fatalf("err = %v; want INVALID_INPUT naming %+q", err, bad)
	}
}

// A copy between servers shows no name on this computer, so a bidi
// control in one does not stop it; a name that leaves the folder does.
func TestCopyBetweenServersKeepsBidiNames(t *testing.T) {
	if !posixHost {
		// pkg/sftp's in-memory server cleans paths with Windows separators
		// there, so `..\evil` becomes a step up and the fixture cannot exist.
		t.Skip("the in-memory server cannot hold a name with a backslash on Windows")
	}
	src, dst := memClient(t), memClient(t)
	file, inner := "/invoice\u202Etxt.exe", "x\u202Ey"
	put(t, src, []string{"/d", "/d2"}, []string{file, "/d/" + inner, `/d2/..\evil`})
	put(t, dst, []string{"/out"}, nil)
	s := testService(t, src)
	for _, p := range []string{file, "/d"} {
		_, run, err := s.copyJob(src, dst, "a", "b", p, "/out")
		if err != nil {
			t.Fatalf("copy %+q: %v", p, err)
		}
		if err := run(context.Background(), testMeter()); err != nil {
			t.Fatalf("copy %+q: %v", p, err)
		}
	}
	for _, p := range []string{"/out" + file, "/out/d/" + inner} {
		if _, err := dst.Lstat(p); err != nil {
			t.Errorf("%+q not copied: %v", p, err)
		}
	}
	_, run, err := s.copyJob(src, dst, "a", "b", "/d2", "/out")
	if err == nil {
		err = run(context.Background(), testMeter())
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.InvalidInput {
		t.Errorf(`copy of a folder holding "..\evil": err = %v; want INVALID_INPUT`, err)
	}
}
