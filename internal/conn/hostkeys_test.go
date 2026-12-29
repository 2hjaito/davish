package conn

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // OpenSSH's hashed host names are HMAC-SHA1
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
)

// newKey is the name the replace tests use.
func newKey(t *testing.T) ssh.PublicKey { t.Helper(); return edKey(t) }

func edKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func ecKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

type fakeAddr string

func (a fakeAddr) Network() string { return "tcp" }
func (a fakeAddr) String() string  { return string(a) }

// check runs the callback for addr with key.
func check(t *testing.T, h *HostKeys, addr string, key ssh.PublicKey) (hostKeyResult, error) {
	t.Helper()
	var res hostKeyResult
	cb, err := h.callback(&res)
	if err != nil {
		t.Fatal(err)
	}
	return res, cb(addr, fakeAddr(addr), key)
}

func newTestHostKeys(t *testing.T, openssh ...string) (*HostKeys, string) {
	t.Helper()
	own := filepath.Join(t.TempDir(), "own_known_hosts")
	return NewHostKeys(own, openssh...), own
}

func TestOpenSSHKnownHostIsTrusted(t *testing.T) {
	key := edKey(t)
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, key)+"\n")
	h, own := newTestHostKeys(t, oc)
	if _, err := check(t, h, "h:22", key); err != nil {
		t.Fatalf("want trusted, got %v", err)
	}
	data, _ := os.ReadFile(own) //nolint:gosec // test file in TempDir
	if len(data) != 0 {
		t.Fatalf("Davish's file was changed: %q", data)
	}
}

func TestOpenSSHMismatchIsAChangedKey(t *testing.T) {
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, edKey(t))+"\n")
	h, _ := newTestHostKeys(t, oc)
	res, err := check(t, h, "h:22", edKey(t))
	if !errors.Is(err, errHostKeyChanged) || !res.changed {
		t.Fatalf("want changed, got %v %+v", err, res)
	}
}

func TestHashedOpenSSHEntryIsFound(t *testing.T) {
	key := edKey(t)
	oc := writeFile(t, knownhosts.Line([]string{knownhosts.HashHostname("h")}, key)+"\n")
	h, _ := newTestHostKeys(t, oc)
	if _, err := check(t, h, "h:22", key); err != nil {
		t.Fatalf("want trusted, got %v", err)
	}
	algos, err := h.algorithms("h:22")
	if err != nil || len(algos) != 1 || algos[0] != ssh.KeyAlgoED25519 {
		t.Fatalf("algos = %v, %v", algos, err)
	}
}

func TestNonDefaultPortEntryIsFound(t *testing.T) {
	key := edKey(t)
	oc := writeFile(t, knownhosts.Line([]string{"[h]:2222"}, key)+"\n")
	h, _ := newTestHostKeys(t, oc)
	if _, err := check(t, h, "h:2222", key); err != nil {
		t.Fatalf("want trusted, got %v", err)
	}
	res, err := check(t, h, "h:22", key)
	if !errors.Is(err, errHostKeyUnknown) || res.unknown == nil {
		t.Fatalf("want unknown, got %v %+v", err, res)
	}
}

func TestRevokedKeyIsRefused(t *testing.T) {
	key := edKey(t)
	oc := writeFile(t, "@revoked "+knownhosts.Line([]string{"*"}, key)+"\n")
	h, _ := newTestHostKeys(t, oc)
	res, err := check(t, h, "h:22", key)
	if !errors.Is(err, errHostKeyChanged) || !res.changed {
		t.Fatalf("want changed, got %v %+v", err, res)
	}
}

func TestBrokenOpenSSHFileIsIgnored(t *testing.T) {
	garbage := writeFile(t, "this is not a known_hosts line\n")
	unreadable := writeFile(t, knownhosts.Line([]string{"h:22"}, edKey(t))+"\n")
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(unreadable, 0o600) }) //nolint:errcheck,gosec // test cleanup
	missing := filepath.Join(t.TempDir(), "nope")
	files := []string{garbage, missing}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		files = append(files, unreadable)
	}
	h, _ := newTestHostKeys(t, files...)
	res, err := check(t, h, "h:22", edKey(t))
	if !errors.Is(err, errHostKeyUnknown) || res.unknown == nil {
		t.Fatalf("want unknown, got %v %+v", err, res)
	}
	if algos, err := h.algorithms("h:22"); err != nil || len(algos) == 0 {
		t.Fatalf("algos = %v, %v", algos, err)
	}
}

func TestOwnFileWinsOverOpenSSH(t *testing.T) {
	own, other := edKey(t), edKey(t)
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, other)+"\n")
	h, _ := newTestHostKeys(t, oc)
	if err := h.Add("h:22", own); err != nil {
		t.Fatal(err)
	}
	if _, err := check(t, h, "h:22", own); err != nil {
		t.Fatalf("own key refused: %v", err)
	}
	if _, err := check(t, h, "h:22", other); !errors.Is(err, errHostKeyChanged) {
		t.Fatalf("want changed, got %v", err)
	}
}

func TestNewHostAsksForEd25519First(t *testing.T) {
	h, _ := newTestHostKeys(t)
	algos, err := h.algorithms("new:22")
	if err != nil || len(algos) < 2 || algos[0] != ssh.KeyAlgoED25519 {
		t.Fatalf("algos = %v, %v", algos, err)
	}
	n := 0
	for _, a := range algos {
		if a == ssh.KeyAlgoED25519 {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("ed25519 listed %d times: %v", n, algos)
	}
	// Old devices offer only ssh-rsa with SHA-1 signatures; the library's
	// default asked for it, so it is still asked for, last.
	if algos[len(algos)-1] != ssh.KeyAlgoRSA || slices.Index(algos, ssh.KeyAlgoRSA) != len(algos)-1 {
		t.Fatalf("ssh-rsa is not listed once, last: %v", algos)
	}
}

func TestOpenSSHKeyTypeComesFirst(t *testing.T) {
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, ecKey(t))+"\n")
	h, _ := newTestHostKeys(t, oc)
	algos, err := h.algorithms("h:22")
	if err != nil || len(algos) != 1 || algos[0] != "ecdsa-sha2-nistp256" {
		t.Fatalf("algos = %v, %v", algos, err)
	}
}

var _ net.Addr = fakeAddr("")

func TestCertAuthorityLineAloneDoesNotDecide(t *testing.T) {
	ca, host := edKey(t), ecKey(t)
	oc := writeFile(t, "@cert-authority "+knownhosts.Line([]string{"*.corp.example"}, ca)+"\n")
	h, _ := newTestHostKeys(t, oc)
	res, err := check(t, h, "a.corp.example:22", host)
	if !errors.Is(err, errHostKeyUnknown) || res.unknown == nil || res.changed {
		t.Fatalf("want unknown, got %v %+v", err, res)
	}
	algos, err := h.algorithms("a.corp.example:22")
	if err != nil || len(algos) < 2 || algos[0] != ssh.KeyAlgoED25519 || !slices.Contains(algos, "ecdsa-sha2-nistp256") {
		t.Fatalf("algos narrowed to the CA's type: %v, %v", algos, err)
	}
}

func TestPinnedKeyRevokedInOpenSSHIsRefused(t *testing.T) {
	key := edKey(t)
	oc := writeFile(t, "@revoked "+knownhosts.Line([]string{"other:22"}, key)+"\n")
	h, _ := newTestHostKeys(t, oc)
	if err := h.Add("h:22", key); err != nil {
		t.Fatal(err)
	}
	res, err := check(t, h, "h:22", key)
	if !errors.Is(err, errHostKeyChanged) || !res.changed {
		t.Fatalf("want changed, got %v %+v", err, res)
	}
}

// garbage is a line no known_hosts reader accepts.
const garbage = "this is not a known_hosts line"

func TestOpenSSHGoodLineSurvivesABadLine(t *testing.T) {
	key := edKey(t)
	good := knownhosts.Line([]string{"h:22"}, key)
	for _, content := range []string{
		garbage + "\n" + good + "\n",
		good + "\n" + garbage + "\n",
	} {
		h, _ := newTestHostKeys(t, writeFile(t, content))
		if _, err := check(t, h, "h:22", key); err != nil {
			t.Fatalf("%q: want trusted, got %v", content, err)
		}
	}
}

func TestOpenSSHRevokedSurvivesABadLine(t *testing.T) {
	key := edKey(t)
	oc := writeFile(t, "@revoked "+knownhosts.Line([]string{"*"}, key)+"\n"+garbage+"\n")
	h, _ := newTestHostKeys(t, oc)
	if err := h.Add("h:22", key); err != nil {
		t.Fatal(err)
	}
	res, err := check(t, h, "h:22", key)
	if !errors.Is(err, errHostKeyChanged) || !res.changed {
		t.Fatalf("want changed, got %v %+v", err, res)
	}
}

// Lines ssh.ParseKnownHosts reads but knownhosts does not, or that OpenSSH
// skips, are skipped on their own too.
func TestOpenSSHLinesTheParserRejectsAreSkippedOneByOne(t *testing.T) {
	key, other := edKey(t), edKey(t)
	bad := []string{
		"@unknown " + knownhosts.Line([]string{"h:22"}, other),
		"@ " + knownhosts.Line([]string{"h:22"}, other),
		"|2|c2FsdA==|aGFzaA== " + knownhosts.Line([]string{"x"}, other)[2:],
		"|1|bm90|!!! " + knownhosts.Line([]string{"x"}, other)[2:],
		knownhosts.Line([]string{"!"}, other),
		"[h " + knownhosts.Line([]string{"x"}, other)[2:],
		"h:22 ssh-rsa " + strings.Fields(knownhosts.Line([]string{"x"}, other))[2],
		"h:22",
	}
	content := strings.Join(bad, "\n") + "\n" + knownhosts.Line([]string{"h:22"}, key) + "\n"
	h, _ := newTestHostKeys(t, writeFile(t, content))
	var buf bytes.Buffer
	h.LogTo(slog.New(slog.NewTextHandler(&buf, nil)))
	if _, err := check(t, h, "h:22", key); err != nil {
		t.Fatalf("want trusted, got %v", err)
	}
	if _, err := check(t, h, "h:22", other); !errors.Is(err, errHostKeyChanged) {
		t.Fatalf("want changed, got %v", err)
	}
	for n := range len(bad) {
		if want := fmt.Sprintf("line=%d\n", n+1); strings.Count(buf.String(), want) != 1 {
			t.Errorf("line %d not logged once as skipped: %q", n+1, buf.String())
		}
	}
	if strings.Contains(buf.String(), fmt.Sprintf("line=%d\n", len(bad)+1)) {
		t.Errorf("the good line was logged as skipped: %q", buf.String())
	}
}

func TestOverlongOpenSSHLineIsSkippedAlone(t *testing.T) {
	key := edKey(t)
	long := knownhosts.Line([]string{"h:22"}, edKey(t)) + " " + strings.Repeat("c", 70<<10)
	h, _ := newTestHostKeys(t, writeFile(t, long+"\n"+knownhosts.Line([]string{"h:22"}, key)+"\n"))
	if _, err := check(t, h, "h:22", key); err != nil {
		t.Fatalf("want trusted, got %v", err)
	}
}

func TestSkippedOpenSSHLineIsLogged(t *testing.T) {
	key := edKey(t)
	blob := strings.Fields(knownhosts.Line([]string{"x"}, key))[2]
	oc := writeFile(t, "# comment\n\nh:22 ssh-rsa "+blob+"\n")
	h, _ := newTestHostKeys(t, oc)
	var buf bytes.Buffer
	h.LogTo(slog.New(slog.NewTextHandler(&buf, nil)))
	if _, err := check(t, h, "h:22", key); !errors.Is(err, errHostKeyUnknown) {
		t.Fatalf("want unknown, got %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, oc) || !strings.Contains(out, "line=3") {
		t.Fatalf("skip not logged with file and line: %q", out)
	}
	if strings.Contains(out, blob) || strings.Contains(out, "line=1") || strings.Contains(out, "line=2") {
		t.Fatalf("log has key material or names a comment: %q", out)
	}
}

func TestUnreadableOpenSSHFileIsLogged(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs file modes")
	}
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, edKey(t))+"\n")
	if err := os.Chmod(oc, 0); err != nil {
		t.Fatal(err)
	}
	h, _ := newTestHostKeys(t, oc)
	var buf bytes.Buffer
	h.LogTo(slog.New(slog.NewTextHandler(&buf, nil)))
	if _, err := check(t, h, "h:22", edKey(t)); !errors.Is(err, errHostKeyUnknown) {
		t.Fatalf("want unknown, got %v", err)
	}
	if !strings.Contains(buf.String(), "level=WARN") || !strings.Contains(buf.String(), oc) {
		t.Fatalf("skip not logged: %q", buf.String())
	}
}

func TestRelativeOpenSSHPathIsIgnored(t *testing.T) {
	key := edKey(t)
	dir := filepath.Dir(writeFile(t, knownhosts.Line([]string{"h:22"}, key)+"\n"))
	t.Chdir(dir)
	h, _ := newTestHostKeys(t, "known_hosts")
	res, err := check(t, h, "h:22", key)
	if !errors.Is(err, errHostKeyUnknown) || res.unknown == nil {
		t.Fatalf("want unknown, got %v %+v", err, res)
	}
}

func TestOpenSSHMismatchNamesTheEntry(t *testing.T) {
	oc := writeFile(t, "# comment\n"+garbage+"\n"+knownhosts.Line([]string{"h:22"}, edKey(t))+"\n")
	h, _ := newTestHostKeys(t, oc)
	res, err := check(t, h, "h:22", edKey(t))
	if !errors.Is(err, errHostKeyChanged) || res.fromFile != oc || res.fromLine != 3 || res.revoked {
		t.Fatalf("want changed at %s:3, got %v %+v", oc, err, res)
	}
}

func TestOpenSSHRevocationNamesTheEntry(t *testing.T) {
	key := edKey(t)
	oc := writeFile(t, garbage+"\n@revoked "+knownhosts.Line([]string{"*"}, key)+"\n")
	h, _ := newTestHostKeys(t, oc)
	res, err := check(t, h, "h:22", key)
	if !errors.Is(err, errHostKeyChanged) || res.fromFile != oc || res.fromLine != 2 || !res.revoked {
		t.Fatalf("want revoked at %s:2, got %v %+v", oc, err, res)
	}
}

func TestOwnPinMismatchNamesNoOpenSSHEntry(t *testing.T) {
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, edKey(t))+"\n")
	h, _ := newTestHostKeys(t, oc)
	if err := h.Add("h:22", edKey(t)); err != nil {
		t.Fatal(err)
	}
	res, err := check(t, h, "h:22", edKey(t))
	if !errors.Is(err, errHostKeyChanged) || res.fromFile != "" {
		t.Fatalf("want changed with no OpenSSH entry, got %v %+v", err, res)
	}
}

func TestChangedKeyLogNamesTheOpenSSHEntry(t *testing.T) {
	var buf bytes.Buffer
	m := NewManager(oneServer{ID: "s"}, passphraseOnly(""), NewHostKeys(filepath.Join(t.TempDir(), "known_hosts")),
		&statusLog{}, slog.New(slog.NewTextHandler(&buf, nil)), Options{})
	t.Cleanup(m.Close)
	res := &hostKeyResult{changed: true, fromFile: "/u/.ssh/known_hosts", fromLine: 7}
	err := m.handshakeError("s", "Srv.Example:2222", res, errHostKeyChanged)
	if code(err) != apperr.ConnHostKeyOpenSSH {
		t.Fatalf("got %v", err)
	}
	// Nothing to replace: the dialog's replace would write Davish's file.
	if _, err := m.HostKeyChange("s"); code(err) != apperr.ConnHostKeyUnknown {
		t.Fatalf("an OpenSSH refusal left a key to replace: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "/u/.ssh/known_hosts:7") || !strings.Contains(out, `ssh-keygen -R \"[srv.example]:2222\" -f \"/u/.ssh/known_hosts\"`) {
		t.Fatalf("log does not name the entry and its removal: %q", out)
	}
	var refused *opensshRefusal
	if !errors.As(err, &refused) || refused.remove != `ssh-keygen -R "[srv.example]:2222" -f "/u/.ssh/known_hosts"` || refused.revoked {
		t.Fatalf("mismatch refusal = %+v, want the removal command and not revoked", refused)
	}
	if strings.Contains(err.Error(), "srv.example") || strings.Contains(err.Error(), "/u/.ssh/") {
		t.Fatalf("error text names the host or the file: %q", err.Error())
	}
	if d := apperr.Detail(err); d != "" {
		t.Fatalf("detail %q, want empty so the bug report stays free of host and path", d)
	}

	buf.Reset()
	res = &hostKeyResult{changed: true, revoked: true, fromFile: "/etc/ssh/ssh_known_hosts", fromLine: 2}
	err = m.handshakeError("s", "srv:22", res, errHostKeyChanged)
	if code(err) != apperr.ConnHostKeyOpenSSH {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(buf.String(), "/etc/ssh/ssh_known_hosts:2") || !strings.Contains(buf.String(), "revoked") {
		t.Fatalf("log does not name the revocation: %q", buf.String())
	}
	if strings.Contains(buf.String(), "ssh-keygen -R") {
		t.Fatalf("revoked key offered a removal command: %q", buf.String())
	}
	refused = nil
	if !errors.As(err, &refused) || refused.remove != "" || !refused.revoked {
		t.Fatalf("revoked refusal = %+v, want no removal command", refused)
	}
}

func TestOpenSSHRefusalStatusKeepsTheCommandOutOfTheBugReport(t *testing.T) {
	log := &statusLog{}
	m := NewManager(oneServer{ID: "s"}, passphraseOnly(""), NewHostKeys(filepath.Join(t.TempDir(), "known_hosts")),
		log, slog.New(slog.DiscardHandler), Options{})
	t.Cleanup(m.Close)

	err := m.handshakeError("s", "192.168.50.173:22", &hostKeyResult{
		changed: true, fromFile: `C:\Users\alice\.ssh\known_hosts`, fromLine: 2,
	}, errHostKeyChanged)
	m.publish("s", StateFailed, err)

	log.mu.Lock()
	if len(log.got) != 1 {
		log.mu.Unlock()
		t.Fatalf("status events = %d, want 1", len(log.got))
	}
	st := log.got[0]
	log.mu.Unlock()
	want := `ssh-keygen -R "192.168.50.173" -f "C:\Users\alice\.ssh\known_hosts"`
	if st.RemoveCommand != want {
		t.Fatalf("removeCommand = %q, want %q", st.RemoveCommand, want)
	}
	if st.HostKeyRevoked {
		t.Fatal("mismatch marked revoked")
	}
	if st.Error == nil || st.Error.Code != apperr.ConnHostKeyOpenSSH {
		t.Fatalf("error = %+v", st.Error)
	}
	if st.Error.Message != "OpenSSH's known_hosts refuses the host key" {
		t.Fatalf("message = %q", st.Error.Message)
	}
	for _, leak := range []string{"192.168.50.173", `C:\Users\alice`, "alice", "ssh-keygen"} {
		if strings.Contains(st.Detail, leak) || strings.Contains(st.Error.Message, leak) {
			t.Fatalf("bug-report fields hold %q: detail=%q message=%q", leak, st.Detail, st.Error.Message)
		}
	}

	err = m.handshakeError("s", "srv:22", &hostKeyResult{
		changed: true, revoked: true, fromFile: "/etc/ssh/ssh_known_hosts", fromLine: 2,
	}, errHostKeyChanged)
	m.publish("s", StateFailed, err)
	log.mu.Lock()
	st = log.got[len(log.got)-1]
	log.mu.Unlock()
	if st.RemoveCommand != "" || !st.HostKeyRevoked {
		t.Fatalf("revoked status remove=%q revoked=%v", st.RemoveCommand, st.HostKeyRevoked)
	}
	if st.Detail != "" || (st.Error != nil && strings.Contains(st.Error.Message, "ssh-keygen")) {
		t.Fatalf("revoked bug-report fields leaked: detail=%q error=%+v", st.Detail, st.Error)
	}
}

func TestOpenSSHHostNameIgnoresCase(t *testing.T) {
	key := ecKey(t)
	for _, name := range []string{"server.example.com", knownhosts.HashHostname("server.example.com")} {
		h, _ := newTestHostKeys(t, writeFile(t, knownhosts.Line([]string{name}, key)+"\n"))
		if _, err := check(t, h, "Server.Example.com:22", key); err != nil {
			t.Fatalf("%s: want trusted, got %v", name, err)
		}
		algos, err := h.algorithms("Server.Example.com:22")
		if err != nil || len(algos) != 1 || algos[0] != "ecdsa-sha2-nistp256" {
			t.Fatalf("%s: algos = %v, %v", name, algos, err)
		}
	}
}

func TestChangedOpenSSHFileIsReread(t *testing.T) {
	first, second := edKey(t), edKey(t)
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, first)+"\n")
	h, _ := newTestHostKeys(t, oc)
	if _, err := check(t, h, "h:22", first); err != nil {
		t.Fatalf("want trusted, got %v", err)
	}
	if err := os.WriteFile(oc, []byte(knownhosts.Line([]string{"h:22"}, second)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(oc, later, later); err != nil {
		t.Fatal(err)
	}
	if _, err := check(t, h, "h:22", second); err != nil {
		t.Fatalf("new key: want trusted, got %v", err)
	}
	if _, err := check(t, h, "h:22", first); !errors.Is(err, errHostKeyChanged) {
		t.Fatalf("old key: want changed, got %v", err)
	}
}

func TestUnchangedOpenSSHFileIsNotReread(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs file modes")
	}
	key := edKey(t)
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, key)+"\n")
	h, _ := newTestHostKeys(t, oc)
	if _, err := check(t, h, "h:22", key); err != nil {
		t.Fatalf("want trusted, got %v", err)
	}
	// A mode change leaves size and modification time alone: a reread
	// would now fail, the kept load does not.
	if err := os.Chmod(oc, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(oc, 0o600) }) //nolint:errcheck,gosec // test cleanup
	if _, err := check(t, h, "h:22", key); err != nil {
		t.Fatalf("want trusted from the kept load, got %v", err)
	}
}

func TestOpenSSHCopyIsRemoved(t *testing.T) {
	tmp := t.TempDir()
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, tmp)
	}
	key := edKey(t)
	h, _ := newTestHostKeys(t, writeFile(t, garbage+"\n"+knownhosts.Line([]string{"h:22"}, key)+"\n"))
	if _, err := check(t, h, "h:22", key); err != nil {
		t.Fatalf("want trusted, got %v", err)
	}
	left, err := os.ReadDir(tmp)
	if err != nil || len(left) != 0 {
		t.Fatalf("temp dir holds %v, %v", left, err)
	}
}

func TestOpenSSHChecksRunConcurrently(t *testing.T) {
	key := edKey(t)
	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, key)+"\n")
	h, _ := newTestHostKeys(t, oc)
	h.LogTo(slog.New(slog.NewTextHandler(io.Discard, nil)))
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := range 16 {
		wg.Go(func() {
			if i%4 == 0 {
				later := time.Now().Add(time.Duration(i) * time.Minute)
				_ = os.Chtimes(oc, later, later)
			}
			var res hostKeyResult
			cb, err := h.callback(&res)
			if err == nil {
				err = cb("h:22", fakeAddr("h:22"), key)
			}
			if err == nil {
				_, err = h.algorithms("h:22")
			}
			if err != nil {
				errs <- fmt.Errorf("run %d: %w", i, err)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func hashed(t *testing.T, host string) string {
	t.Helper()
	salt := make([]byte, 20)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, salt)
	mac.Write([]byte(host))
	return "|1|" + base64.StdEncoding.EncodeToString(salt) + "|" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// A known_hosts with the host to replace in several forms next to lines that
// must survive untouched.
type keyFile struct {
	path                 string
	plain, multi, hashed ssh.PublicKey // pinned for the host: replaced
	revoked, other       ssh.PublicKey // must stay
	keep                 []string      // lines that must stay byte for byte
}

func writeKeyFile(t *testing.T) keyFile {
	t.Helper()
	f := keyFile{
		path:  filepath.Join(t.TempDir(), "known_hosts"),
		plain: newKey(t), multi: newKey(t), hashed: newKey(t), revoked: newKey(t), other: newKey(t),
	}
	other := knownhosts.Line([]string{"other.example"}, f.other) + " a comment that must stay"
	revoked := "@revoked " + knownhosts.Line([]string{"srv.example"}, f.revoked)
	otherPort := knownhosts.Line([]string{"[srv.example]:2222"}, f.other)
	otherHashed := knownhosts.Line([]string{hashed(t, "other.example")}, f.other)
	f.keep = []string{"# Davish's own known_hosts", "", other, revoked, otherPort, otherHashed}
	lines := []string{
		f.keep[0],
		knownhosts.Line([]string{"srv.example"}, f.plain),
		f.keep[1],
		other,
		knownhosts.Line([]string{"srv.example", "alias.example"}, f.multi),
		revoked,
		otherPort,
		knownhosts.Line([]string{hashed(t, "srv.example")}, f.hashed),
		otherHashed,
	}
	if err := os.WriteFile(f.path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func fingerprints(keys ...ssh.PublicKey) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, Fingerprint(k))
	}
	return out
}

func TestPinnedListsOnlyWhatReplaceRemoves(t *testing.T) {
	f := writeKeyFile(t)
	got, err := NewHostKeys(f.path).Pinned("srv.example:22")
	if err != nil {
		t.Fatal(err)
	}
	var fps []string
	for _, p := range got {
		fps = append(fps, p.Fingerprint)
	}
	slices.Sort(fps)
	want := fingerprints(f.plain, f.multi, f.hashed)
	slices.Sort(want)
	if !slices.Equal(fps, want) {
		t.Fatalf("pinned = %v, want %v (never the revoked key, another host or another port)", fps, want)
	}
}

func TestReplaceKeepsEverythingElse(t *testing.T) {
	f := writeKeyFile(t)
	h := NewHostKeys(f.path)
	fresh := newKey(t)
	if err := h.Replace("srv.example:22", fingerprints(f.plain, f.multi, f.hashed), fresh); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for _, keep := range f.keep {
		if !slices.Contains(lines, keep) {
			t.Errorf("line removed or changed: %q", keep)
		}
	}
	// The alias on the shared line keeps its key; only srv.example left it.
	if !slices.Contains(lines, knownhosts.Line([]string{"alias.example"}, f.multi)) {
		t.Error("the other host of a shared line lost its key")
	}
	for _, gone := range []ssh.PublicKey{f.plain, f.multi, f.hashed} {
		if pinned, _ := h.Pinned("srv.example:22"); slices.ContainsFunc(pinned, func(p PinnedKey) bool { return p.Fingerprint == Fingerprint(gone) }) {
			t.Errorf("old key %s still pinned", Fingerprint(gone))
		}
	}

	// The new key is accepted, the revocation still holds.
	check, err := knownhosts.New(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := check("srv.example:22", fakeAddr("192.0.2.1:22"), fresh); err != nil {
		t.Errorf("new key refused: %v", err)
	}
	var ke *knownhosts.RevokedError
	if err := check("srv.example:22", fakeAddr("192.0.2.1:22"), f.revoked); !errors.As(err, &ke) {
		t.Errorf("revoked key no longer revoked: %v", err)
	}
	// Windows has no Unix modes (access follows the folder's ACL).
	if info, err := os.Stat(f.path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("mode = %v, %v; want 0600", info.Mode(), err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(f.path), ".known_hosts-*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

func TestReplaceRefusesWhatWasNotShown(t *testing.T) {
	f := writeKeyFile(t)
	before, _ := os.ReadFile(f.path)
	h := NewHostKeys(f.path)
	for name, shown := range map[string][]string{
		"one missing":   fingerprints(f.plain, f.multi),
		"one too many":  fingerprints(f.plain, f.multi, f.hashed, f.other),
		"another host":  fingerprints(f.other),
		"nothing shown": nil,
	} {
		err := h.Replace("srv.example:22", shown, newKey(t))
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != apperr.FSStale {
			t.Errorf("%s: err = %v; want FS_STALE", name, err)
		}
	}
	after, _ := os.ReadFile(f.path)
	if string(before) != string(after) {
		t.Fatal("a refused replace changed the file")
	}
}

func TestHashedMatch(t *testing.T) {
	h := hashed(t, "srv.example")
	if !hashedMatch(h, "srv.example") || hashedMatch(h, "srv.example2") || hashedMatch("|1|bad|bad", "srv.example") || hashedMatch("srv.example", "srv.example") {
		t.Fatal("hashed match is wrong")
	}
}

// Only a key Davish's own file refused can be replaced from the dialog:
// Replace writes that file. A key an OpenSSH entry refuses, or one OpenSSH
// marks @revoked, offers nothing to replace, even when Davish pinned it.
func TestOnlyDavishsOwnRefusalOffersAReplacement(t *testing.T) {
	pinned, shown := edKey(t), edKey(t)

	h, own := newTestHostKeys(t)
	if err := os.WriteFile(own, []byte(knownhosts.Line([]string{"h:22"}, pinned)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := check(t, h, "h:22", shown)
	if !errors.Is(err, errHostKeyChanged) || res.presented == nil || Fingerprint(res.presented) != Fingerprint(shown) {
		t.Fatalf("Davish's own pin: want a key to replace, got %v %+v", err, res)
	}

	oc := writeFile(t, knownhosts.Line([]string{"h:22"}, pinned)+"\n")
	h, _ = newTestHostKeys(t, oc)
	res, err = check(t, h, "h:22", shown)
	if !errors.Is(err, errHostKeyChanged) || res.presented != nil || res.fromFile != oc {
		t.Fatalf("OpenSSH's entry: want changed with nothing to replace, got %v %+v", err, res)
	}

	revoked := writeFile(t, "@revoked "+knownhosts.Line([]string{"*"}, shown)+"\n")
	h, own = newTestHostKeys(t, revoked)
	if err := os.WriteFile(own, []byte(knownhosts.Line([]string{"h:22"}, shown)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err = check(t, h, "h:22", shown)
	if !errors.Is(err, errHostKeyChanged) || !res.revoked || res.presented != nil {
		t.Fatalf("revoked key: want refused with nothing to replace, got %v %+v", err, res)
	}
}
