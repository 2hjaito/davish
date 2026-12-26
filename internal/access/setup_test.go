package access

import (
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func status(t *testing.T, parts map[string]string) Status {
	t.Helper()
	// A server that may be set up, changed by parts.
	base := map[string]string{
		"eff":     "allowusers tester\nallowusers sudoer",
		"include": "yes",
		"ours":    "",
		"version": "OpenSSH_9.6p1 Ubuntu-3ubuntu13.20, OpenSSL 3.0.13 30 Jan 2024",
		"users":   "",
		"links":   "",
		"modes":   "",
		"keygen":  "/usr/bin/ssh-keygen",
		"clock":   "1798365600",
	}
	for k, v := range parts {
		base[k] = v
	}
	var b strings.Builder
	for _, k := range []string{"eff", "include", "ours", "version", "users", "links", "modes", "keygen", "clock"} {
		b.WriteString("--" + k + "--\n" + base[k] + "\n")
	}
	return ParseStatus([]byte(b.String()), time.Unix(1798365600, 0))
}

func TestParseStatusReady(t *testing.T) {
	st := status(t, nil)
	if len(st.Blocked) != 0 {
		t.Errorf("blocked %v", st.Blocked)
	}
	if !st.AllowUsers || st.Version != "9.6" || st.Ours || st.Skew != 0 {
		t.Errorf("%+v", st)
	}
}

func TestParseStatusBlocks(t *testing.T) {
	cases := []struct {
		name  string
		parts map[string]string
		want  string
	}{
		{"no include", map[string]string{"include": ""}, BlockNoInclude},
		{"old ssh", map[string]string{"version": "OpenSSH_8.1p1"}, BlockOldSSH},
		{"no version", map[string]string{"version": "sh: ssh: not found"}, BlockOldSSH},
		{"C3 ca", map[string]string{"eff": "trustedusercakeys /etc/ssh/corp_ca.pub"}, BlockCAExists},
		{"C3 principals", map[string]string{"eff": "authorizedprincipalsfile /etc/ssh/p/%u"}, BlockCAExists},
		{"C3 krl", map[string]string{"eff": "revokedkeys /etc/ssh/krl"}, BlockCAExists},
		{"C3 our paths but not our drop-in", map[string]string{"eff": "trustedusercakeys " + CAFile}, BlockCAExists},
		{"groups", map[string]string{"eff": "allowgroups ssh-users"}, BlockGroups},
		{"deny star", map[string]string{"eff": "denyusers *"}, BlockDenied},
		{"deny davish", map[string]string{"eff": "denyusers davish-*@10.0.0.1"}, BlockDenied},
		{"deny group", map[string]string{"eff": "denygroups davish*"}, BlockDenied},
		{"C7 users", map[string]string{"users": "davish-old"}, BlockUsers},
		{"C5 link", map[string]string{"links": Dir}, BlockSymlink},
		{"keygen", map[string]string{"keygen": ""}, BlockNoKRLTools},
	}
	for _, c := range cases {
		st := status(t, c.parts)
		if !slices.Contains(st.Blocked, c.want) {
			t.Errorf("%s: blocked %v, want %s", c.name, st.Blocked, c.want)
		}
	}
}

func TestParseStatusOurs(t *testing.T) {
	// Davish's own setup is there: its values and its users do not block,
	// and its AllowUsers line alone does not count as the server's.
	st := status(t, map[string]string{
		"ours": "yes",
		"eff": "trustedusercakeys " + CAFile + "\nauthorizedprincipalsfile " + Principals + "/%u\nrevokedkeys " + KRLFile +
			"\nallowusers davish-*\ndenyusers nobody",
		"users": "davish-intern",
		"modes": Dir + " root 755\n" + Principals + " root 755\n" + CAFile + " root 644\n" + KRLFile + " root 600",
		"clock": "1798365720",
	})
	if len(st.Blocked) != 0 {
		t.Errorf("blocked %v", st.Blocked)
	}
	if st.AllowUsers {
		t.Error("Davish's own AllowUsers line counts as the server's")
	}
	if len(st.BadModes) != 1 || !strings.HasPrefix(st.BadModes[0], KRLFile) {
		t.Errorf("C4 bad modes %v", st.BadModes)
	}
	if st.Skew != 120 {
		t.Errorf("skew %d", st.Skew)
	}
}

func TestDropIn(t *testing.T) {
	with, without := dropInText(true), dropInText(false)
	if !strings.Contains(with, "\nAllowUsers davish-*\n") || strings.Contains(without, "AllowUsers") {
		t.Error("AllowUsers only when the server has it")
	}
	// The Match block is last, so nothing global follows it.
	i := strings.Index(with, "Match User davish-*")
	for _, l := range []string{"TrustedUserCAKeys", "AuthorizedPrincipalsFile", "RevokedKeys", "AllowUsers"} {
		if j := strings.Index(with, l+" "); j < 0 || j > i {
			t.Errorf("%s missing or inside the Match block", l)
		}
	}
	for _, l := range []string{"AuthorizedKeysFile none", "PasswordAuthentication no", "KbdInteractiveAuthentication no",
		"AllowTcpForwarding no", "AllowAgentForwarding no", "AllowStreamLocalForwarding no", "X11Forwarding no",
		"PermitTunnel no", "PermitUserRC no"} {
		if j := strings.Index(with, "    "+l+"\n"); j < i {
			t.Errorf("%q missing from the Match block", l)
		}
	}
}

func TestPlanSetup(t *testing.T) {
	ca := newTestCA(t)
	st := status(t, nil)
	p, err := PlanSetup([]ssh.PublicKey{ca.PublicKey()}, st, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.Setup.Command, "sudo -n sh -c ") || !strings.HasPrefix(p.Setup.Terminal, "sudo sh -c ") {
		t.Errorf("forms %q %q", p.Setup.Command[:20], p.Setup.Terminal[:20])
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(ca.PublicKey())))
	for _, want := range []string{line, "sshd -t", "sleep 120", "DAVISH_PENDING", "mv -f"} {
		if !strings.Contains(p.Setup.Command, want) {
			t.Errorf("setup lacks %q", want)
		}
	}
	// C2: the KRL is made before the drop-in is written.
	krl, drop := strings.Index(p.Setup.Command, "ssh-keygen -q -k"), strings.Index(p.Setup.Command, `"$t" `+DropIn)
	if krl < 0 || drop < 0 || krl > drop {
		t.Error("the drop-in comes before the KRL")
	}
	// Remove takes the drop-in away before the files it points at.
	if strings.Index(p.Remove.Command, "rm -f "+DropIn) > strings.Index(p.Remove.Command, "rm -f "+CAFile) {
		t.Error("remove deletes the KRL before the drop-in")
	}
	root, _ := PlanSetup([]ssh.PublicKey{ca.PublicKey()}, st, true)
	if strings.Contains(root.Setup.Command, "sudo") {
		t.Error("the root form uses sudo")
	}
	if _, err := PlanSetup(nil, st, false); err == nil {
		t.Error("a plan with no CA")
	}
	if _, err := PlanSetup([]ssh.PublicKey{edKey(t), nil}, st, false); err == nil {
		t.Error("a nil CA key")
	}
}
