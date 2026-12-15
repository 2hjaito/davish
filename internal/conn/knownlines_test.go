package conn

import (
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestKnownLines(t *testing.T) {
	mk := func() ssh.PublicKey {
		pub, _, _ := ed25519.GenerateKey(rand.Reader)
		k, _ := ssh.NewPublicKey(pub)
		return k
	}
	web, other, revoked := mk(), mk(), mk()
	path := filepath.Join(t.TempDir(), "known_hosts")
	data := knownhosts.Line([]string{"[web.example]:2222"}, web) + "\n" +
		knownhosts.Line([]string{"web.example"}, other) + "\n" +
		"@revoked " + knownhosts.Line([]string{"[web.example]:2222"}, revoked) + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := NewHostKeys(path).KnownLines("web.example:2222")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != knownhosts.Line([]string{"[web.example]:2222"}, web) {
		t.Fatalf("got %q", got)
	}
	if got, _ := NewHostKeys(filepath.Join(t.TempDir(), "none")).KnownLines("a:22"); len(got) != 0 || strings.Join(got, "") != "" {
		t.Fatalf("missing file: %q", got)
	}
}
