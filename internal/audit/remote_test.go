package audit

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/ssh"

	"davish/internal/fakessh"
)

func needSh(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX sh")
	}
}

// pathAfter runs the PATH setup for share under sh started with path, and
// returns the PATH a command then sees.
func pathAfter(t *testing.T, share, path string) string {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", pathSetup(share)+`printf '%s' "$PATH"`) //nolint:gosec // fixed setup run on a temp tree
	cmd.Env = []string{"PATH=" + path}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("sh: %v", err)
	}
	return string(out)
}

func pathHas(path, dir string) bool {
	return strings.Contains(":"+path+":", ":"+dir+":")
}

// sshd gives a command its compiled-in PATH, often /usr/bin:/bin, not the
// one a login shell builds: programs in /usr/local/bin (Docker on Synology),
// the sbin folders or /opt/bin (Entware) were "not installed" (#344, #263).
func TestPathSetupAddsTheFoldersSshdLeavesOut(t *testing.T) {
	needSh(t)
	got := pathAfter(t, t.TempDir(), "/usr/bin:/bin")
	if !strings.HasPrefix(got, "/usr/bin:/bin:") {
		t.Fatalf("PATH = %q: the server's own folders must come first", got)
	}
	for _, d := range []string{"/usr/local/sbin", "/usr/local/bin", "/usr/sbin", "/sbin", "/opt/bin", "/opt/sbin"} {
		if !pathHas(got, d) {
			t.Errorf("PATH = %q, missing %s", got, d)
		}
	}
}

// An empty PATH must not gain an empty entry, which sh reads as the
// current folder.
func TestPathSetupAddsNoEmptyEntry(t *testing.T) {
	needSh(t)
	got := pathAfter(t, t.TempDir(), "")
	if strings.HasPrefix(got, ":") || strings.Contains(got, "::") || strings.HasSuffix(got, ":") {
		t.Fatalf("PATH = %q has an empty entry", got)
	}
}

// QNAP's Container Station keeps docker in the volume that holds the apps
// (/share/CACHEDEV1_DATA/.qpkg/container-station/bin), on no PATH sshd
// knows (#344). Shares are links in /share too, and anyone who can write
// to a share could put a "docker" there, so only volume roots count.
func TestPathSetupFindsContainerStationOnQNAPVolumesOnly(t *testing.T) {
	needSh(t)
	share := t.TempDir()
	for _, d := range []string{
		"CACHEDEV1_DATA/.qpkg/container-station/bin",
		"MD0_DATA/.qpkg/container-station/bin",
		"Public/.qpkg/container-station/bin",
	} {
		if err := os.MkdirAll(filepath.Join(share, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	got := pathAfter(t, share, "/usr/bin:/bin")
	for _, d := range []string{"CACHEDEV1_DATA", "MD0_DATA"} {
		if want := filepath.Join(share, d, ".qpkg/container-station/bin"); !pathHas(got, want) {
			t.Errorf("PATH = %q, missing %s", got, want)
		}
	}
	if pathHas(got, filepath.Join(share, "Public/.qpkg/container-station/bin")) {
		t.Errorf("PATH = %q takes programs from a share", got)
	}
}

type oneClient struct{ c *ssh.Client }

func (o oneClient) Client(string) (*ssh.Client, error) { return o.c, nil }

// The runner sends every line with that PATH, and the log keeps the line
// as written.
func TestRunnerSendsTheLineWithThePathSetup(t *testing.T) {
	var (
		mu  sync.Mutex
		got string
	)
	srv := fakessh.Start(t, func(ch ssh.Channel, req *ssh.Request) {
		if req.WantReply {
			req.Reply(req.Type == "exec", nil) //nolint:errcheck,gosec // the client may be gone
		}
		if req.Type == "exec" {
			mu.Lock()
			got = fakessh.Command(req)
			mu.Unlock()
			fakessh.Exit(ch, 0)
		}
	})
	log := New(&recorder{})
	r := NewRunner(SSHSource(oneClient{srv.Dial(t)}), log)

	if _, err := r.RunLine(context.Background(), "s", "test", "docker ps"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if want := RemoteLine("docker ps"); got != want {
		t.Fatalf("sent %q, want %q", got, want)
	}
	if e := log.Entries(); len(e) != 1 || e[0].Command != "docker ps" {
		t.Fatalf("log = %+v, want the line as written", e)
	}
}

// "Copy details" puts recent log lines into messages people paste into
// public issues, so a token in a clone URL must not reach the log.
func TestCloneLogHasNoToken(t *testing.T) {
	srv := fakessh.Start(t, func(ch ssh.Channel, req *ssh.Request) {
		if req.WantReply {
			req.Reply(req.Type == "exec", nil) //nolint:errcheck,gosec // the client may be gone
		}
		if req.Type == "exec" {
			fakessh.Exit(ch, 0)
		}
	})
	var buf bytes.Buffer
	r := NewRunner(SSHSource(oneClient{srv.Dial(t)}), New(&recorder{}))
	r.LogTo(slog.New(slog.NewTextHandler(&buf, nil)))

	line := "git clone -- 'https://ghp_SECRETTOKEN:x-oauth@github.com/o/r.git' /srv/r" //nolint:gosec // test fixture, not a credential
	if _, err := r.RunLine(context.Background(), "s", "git", line); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "SECRETTOKEN") || strings.Contains(buf.String(), "x-oauth") {
		t.Fatalf("log has the token: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "github.com/o/r.git") {
		t.Fatalf("log lost the URL: %s", buf.String())
	}
}

func TestRedactURL(t *testing.T) {
	for in, want := range map[string]string{
		"git clone https://tok@host/a.git":   "git clone https://***@host/a.git",
		"git clone 'https://u:p@host/a.git'": "git clone 'https://***@host/a.git'",
		"git clone ssh://git@host/a.git":     "git clone ssh://***@host/a.git",
		"ls /srv/a@b":                        "ls /srv/a@b",
	} {
		if got := redactURL(in); got != want {
			t.Errorf("redactURL(%q) = %q, want %q", in, got, want)
		}
	}
}
