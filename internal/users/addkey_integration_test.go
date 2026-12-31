//go:build integration

package users

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/testsshd"
)

func addKey(t *testing.T, s *Service, id, name, key string) (bool, error) {
	t.Helper()
	p, err := s.PlanAddKey(context.Background(), id, name, key)
	if err != nil {
		return false, err
	}
	return s.AddKey(context.Background(), id, name, key, p.Command)
}

func TestAddKeyOnRealServer(t *testing.T) {
	clean(t)
	t.Cleanup(func() {
		sh(t, `rm -f /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`)
		clean(t)
	})
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	// A key someone put there before: it stays, and the new one is added
	// on a line of its own even when the file did not end in a newline.
	sh(t, `install -d -o itu-hood -g itu-hood -m 700 /home/itu-hood/.ssh && printf 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOldKeyOldKeyOldKeyOldKeyOldKeyOldKeyOldKe old' > /home/itu-hood/.ssh/authorized_keys && chown itu-hood: /home/itu-hood/.ssh/authorized_keys && chmod 600 /home/itu-hood/.ssh/authorized_keys`)
	before := sh(t, others)

	key, line := signer(t)
	if already, err := addKey(t, s, id, "itu-hood", line); err != nil || already {
		t.Fatalf("add: %v %v", already, err)
	}
	if already, err := addKey(t, s, id, "itu-hood", line); err != nil || !already {
		t.Errorf("second add: %v %v", already, err)
	}
	got := sh(t, `cat /home/itu-hood/.ssh/authorized_keys; stat -c '%a %U' /home/itu-hood/.ssh/authorized_keys`)
	if !strings.Contains(got, " old\nssh-ed25519 ") || strings.Count(got, "hood@laptop") != 1 || !strings.Contains(got, "600 itu-hood") {
		t.Errorf("authorized_keys:\n%s", got)
	}

	sh(t, `echo 'AllowUsers itu-hood' > /etc/ssh/sshd_config.d/45-itu.conf && systemctl reload ssh && sleep 1`)
	c, err := ssh.Dial("tcp", net.JoinHostPort(testsshd.Host, fmt.Sprint(testsshd.Port)), &ssh.ClientConfig{
		User: "itu-hood", Auth: []ssh.AuthMethod{ssh.PublicKeys(key)},
		HostKeyCallback: ssh.FixedHostKey(testsshd.HostKey(t)), Timeout: 10 * time.Second,
	})
	if err != nil {
		t.Fatalf("login with the added key: %v", err)
	}
	_ = c.Close()

	if after := sh(t, others); after != before {
		t.Errorf("other accounts changed:\n%s", lineDiff(before, after))
	}
}

// authorized_keys as a link to another file: nothing is written there.
func TestAddKeyRefusesALink(t *testing.T) {
	clean(t)
	t.Cleanup(func() { clean(t) })
	s, id := service(t)
	ctx := context.Background()
	sp := Spec{Name: "itu-hood"}
	p, _ := s.PlanCreate(ctx, id, sp)
	if err := s.Create(ctx, id, sp, p.Command); err != nil {
		t.Fatal(err)
	}
	sh(t, `mkdir -p /tmp/itu-victim && echo keep > /tmp/itu-victim/target
install -d -o itu-hood -g itu-hood -m 700 /home/itu-hood/.ssh && ln -s /tmp/itu-victim/target /home/itu-hood/.ssh/authorized_keys`)
	_, line := signer(t)
	if _, err := addKey(t, s, id, "itu-hood", line); err == nil {
		t.Fatal("wrote through a link")
	}
	if got := strings.TrimSpace(sh(t, `cat /tmp/itu-victim/target`)); got != "keep" {
		t.Errorf("the link's target changed: %q", got)
	}
}

func TestAddKeyRefusesSystemAccounts(t *testing.T) {
	s, id := service(t)
	_, line := signer(t)
	before := sh(t, `sha256sum /root/.ssh/authorized_keys 2>/dev/null || echo none`)
	if _, err := addKey(t, s, id, "daemon", line); err == nil || !strings.Contains(err.Error(), "system account") {
		t.Errorf("daemon: %v", err)
	}
	if _, err := s.PlanAddKey(context.Background(), id, "root", `command="sh" `+line); err == nil {
		t.Error("planned a key with options")
	}
	if after := sh(t, `sha256sum /root/.ssh/authorized_keys 2>/dev/null || echo none`); after != before {
		t.Error("root's keys changed")
	}
}
