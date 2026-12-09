package conn

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // OpenSSH's hashed host names are HMAC-SHA1
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
)

func newKey(t *testing.T) ssh.PublicKey {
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
	if err := check("srv.example:22", fakeAddr{}, fresh); err != nil {
		t.Errorf("new key refused: %v", err)
	}
	var ke *knownhosts.RevokedError
	if err := check("srv.example:22", fakeAddr{}, f.revoked); !errors.As(err, &ke) {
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

type fakeAddr struct{}

func (fakeAddr) Network() string { return "tcp" }
func (fakeAddr) String() string  { return "192.0.2.1:22" }
