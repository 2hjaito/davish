//go:build integration

package access

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"davish/internal/apperr"
	"davish/internal/conn"
	"davish/internal/store"
	"davish/internal/testsshd"
)

type quietEmit struct{}

func (quietEmit) Emit(string, any) {}

// memberManager is a conn.Manager on the member's device with one server
// saved as an access login.
func memberManager(t *testing.T, user string) (*conn.Manager, *store.Secrets, string) {
	t.Helper()
	dir := t.TempDir()
	sec := store.NewSecrets(memKeyring{})
	st := store.New(dir, sec)
	srv, err := st.Save(context.Background(), store.Server{
		Name: "granted", Host: testsshd.Host, Port: testsshd.Port, User: user, Auth: store.AuthAccess,
	})
	if err != nil {
		t.Fatal(err)
	}
	addr := testsshd.Host + ":" + strconv.Itoa(testsshd.Port)
	hk := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(hk, []byte(knownhosts.Line([]string{knownhosts.Normalize(addr)}, testsshd.HostKey(t))+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := conn.NewManager(st, sec, conn.NewHostKeys(hk), quietEmit{}, testsshd.Quiet(), conn.Options{
		AccessSigner: func(s conn.SecretSource, id string, at time.Time) (ssh.Signer, error) { return Signer(s, id, at) },
	})
	t.Cleanup(m.Close)
	return m, sec, srv.ID
}

// The member's Davish connects with the key it made and the certificate it
// was given, and an expired certificate fails before any connection.
func TestMemberConnects(t *testing.T) {
	cleanSetup(t)
	t.Cleanup(func() { cleanSetup(t) })
	om, k, oid := sudoer(t)
	ctx := context.Background()
	ca, cas := caKeys(t)
	if err := setUp(t, om, k, oid, cas, om); err != nil {
		t.Fatal(err)
	}
	u := UserSpec{Name: itUser, Server: "00000000000000a1"}
	plan, _ := PlanUser(u, false)
	if err := CreateUser(ctx, k, oid, u, false, plan.Create.Command); err != nil {
		t.Fatal(err)
	}

	m, sec, id := memberManager(t, itUser)
	if err := m.Connect(ctx, id); codeOf(err) != apperr.ConnAccessExpired {
		t.Fatalf("before any grant: %v", err)
	}
	key, err := MemberKey(sec, id, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := Sign(ca.Signer(), Request{ID: reqID, Member: ssh.FingerprintSHA256(key), User: itUser, Server: u.Server, Key: key, Duration: time.Hour}, time.Now(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveGrant(sec, id, string(ssh.MarshalAuthorizedKey(cert)), time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := m.Connect(ctx, id); err != nil {
		t.Fatalf("with a grant: %v", err)
	}
	if out := testsshd.Run(t, m, id, "id -un"); out != itUser {
		t.Errorf("logged in as %q", out)
	}
	m.Disconnect(id)

	// An expired certificate is refused on this device, with its own code.
	old, err := Sign(ca.Signer(), Request{ID: reqID, Member: ssh.FingerprintSHA256(key), User: itUser, Server: u.Server, Key: key, Duration: time.Hour}, time.Now().Add(-3*time.Hour), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := sec.Set(id, store.SecretAccessCert, string(ssh.MarshalAuthorizedKey(old))); err != nil {
		t.Fatal(err)
	}
	if err := m.Connect(ctx, id); codeOf(err) != apperr.ConnAccessExpired {
		t.Errorf("expired: %v", err)
	}
}
