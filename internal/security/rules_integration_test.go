//go:build integration

package security_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/security"
	"davish/internal/sudo"
	"davish/internal/testsshd"
)

// Deleting one ufw rule removes that rule and nothing else: the rules
// around it, one with a comment and a deny among them, stay. The rule
// that lets SSH in is refused, and a rule already gone is reported, not
// "deleted" again. ufw stays off on the test server.
func TestDeleteRuleRemovesOnlyThatRule(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	k := sudo.New(run)
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	s := security.New(run)
	s.UseRoot(k)

	asRoot := func(line string) string {
		t.Helper()
		res, err := k.Run(ctx, id, "test", line, nil)
		if err != nil || res.Exit != 0 {
			t.Fatalf("%s: %v %s%s", line, err, res.Stdout, res.Stderr)
		}
		return string(res.Stdout)
	}
	keep := []string{
		"ufw allow 22/tcp",
		"ufw allow 8091/tcp comment 'keep me'",
		"ufw deny from 203.0.113.50",
		"ufw allow 8093/tcp",
	}
	const target = "ufw allow 8092/tcp"
	t.Cleanup(func() {
		k.Run(ctx, id, "test", "ufw delete allow 22/tcp; ufw delete allow 8091/tcp; ufw delete allow 8092/tcp;"+ //nolint:errcheck,gosec // best effort
			" ufw delete deny from 203.0.113.50; ufw delete allow 8093/tcp", nil)
	})
	asRoot("ufw allow 22/tcp && ufw allow 8091/tcp comment 'keep me' && ufw allow 8092/tcp" +
		" && ufw deny from 203.0.113.50 && ufw allow 8093/tcp")

	r, err := s.Report(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range append(slices.Clone(keep), target) {
		if !slices.Contains(r.UFW.Added, l) {
			t.Fatalf("report lists %q, want %q among them", r.UFW.Added, l)
		}
	}

	plan, err := security.PlanDeleteRule(target, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteRule(ctx, id, target, plan.Command); err != nil {
		t.Fatalf("delete: %v", err)
	}
	added := asRoot("ufw show added")
	if strings.Contains(added, target+"\n") {
		t.Errorf("%q is still there:\n%s", target, added)
	}
	for _, l := range keep {
		if !strings.Contains(added, l+"\n") {
			t.Errorf("%q went with it:\n%s", l, added)
		}
	}

	// Gone already: reported as changed, nothing else touched.
	if err := s.DeleteRule(ctx, id, target, plan.Command); code(err) != apperr.FSStale {
		t.Errorf("second delete: %v", err)
	}
	// The only rule that lets SSH in.
	ssh, _ := security.PlanDeleteRule("ufw allow 22/tcp", false)
	if err := s.DeleteRule(ctx, id, "ufw allow 22/tcp", ssh.Command); code(err) != apperr.SecWouldLockOut {
		t.Errorf("deleting the SSH rule: %v", err)
	}
	if added := asRoot("ufw show added"); !strings.Contains(added, "ufw allow 22/tcp\n") {
		t.Errorf("the SSH rule went:\n%s", added)
	}
}

// An added rule is listed back exactly as Davish built it, so the same
// line deletes it; a deny that would shut out the SSH login is refused
// and nothing is added.
func TestAddRuleListsBackAndDeletes(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	k := sudo.New(run)
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	s := security.New(run)
	s.UseRoot(k)
	shown := func() string {
		t.Helper()
		res, err := k.Run(ctx, id, "test", "ufw show added", nil)
		if err != nil || res.Exit != 0 {
			t.Fatalf("ufw show added: %v %s", err, res.Stderr)
		}
		return string(res.Stdout)
	}
	specs := map[string]security.RuleSpec{
		"ufw allow 8101/tcp":                                     {Action: "allow", Port: "8101", Proto: "tcp"},
		"ufw allow 8102,8103/udp":                                {Action: "allow", Port: "8102,8103", Proto: "udp"},
		"ufw limit 8104:8106/tcp":                                {Action: "limit", Port: "8104:8106", Proto: "tcp"},
		"ufw allow from 10.20.0.0/16 to any port 8107 proto tcp": {Action: "allow", Port: "8107", Proto: "tcp", From: "10.20.0.0/16"},
		"ufw deny from 203.0.113.60":                             {Action: "deny", From: "203.0.113.60"},
	}
	t.Cleanup(func() {
		for line := range specs {
			k.Run(ctx, id, "test", "ufw delete "+strings.TrimPrefix(line, "ufw "), nil) //nolint:errcheck,gosec // best effort
		}
	})
	for line, spec := range specs {
		plan, err := security.PlanAddRule(spec, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.AddRule(ctx, id, spec, plan.Command); err != nil {
			t.Fatalf("add %q: %v", line, err)
		}
		if !strings.Contains(shown(), line+"\n") {
			t.Fatalf("%q is not listed back:\n%s", line, shown())
		}
	}

	ssh := security.RuleSpec{Action: "deny", Port: "22", Proto: "tcp"}
	plan, _ := security.PlanAddRule(ssh, false)
	if err := s.AddRule(ctx, id, ssh, plan.Command); code(err) != apperr.SecWouldLockOut {
		t.Errorf("deny 22/tcp: %v", err)
	}
	if strings.Contains(shown(), "ufw deny 22/tcp") {
		t.Error("deny 22/tcp was added")
	}

	// The listed line deletes the rule, and only that one.
	del, _ := security.PlanDeleteRule("ufw allow 8101/tcp", false)
	if err := s.DeleteRule(ctx, id, "ufw allow 8101/tcp", del.Command); err != nil {
		t.Fatalf("delete: %v", err)
	}
	after := shown()
	for line := range specs {
		if got := strings.Contains(after, line+"\n"); got != (line != "ufw allow 8101/tcp") {
			t.Errorf("%q listed %v after the delete:\n%s", line, got, after)
		}
	}
}

// Before ufw is turned on, Davish knows whether a rule lets its SSH login
// in. Turning ufw off keeps the rules. ufw is never turned on here.
func TestCheckEnableAndDisable(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.ConnectAs(t, testsshd.Sudoer)
	run := audit.NewRunner(audit.SSHSource(m), audit.New(discard{}))
	k := sudo.New(run)
	if err := k.SetPassword(ctx, id, []byte(testsshd.SudoPassword)); err != nil {
		t.Fatal(err)
	}
	s := security.New(run)
	s.UseRoot(k)
	t.Cleanup(func() { k.Run(ctx, id, "test", "ufw delete allow 22/tcp", nil) }) //nolint:errcheck,gosec // best effort

	c, err := s.CheckEnable(ctx, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if c.SSHAllowed || c.SSHPort != 22 || c.DefaultIncoming != "deny" || c.Command != "sudo ufw enable" {
		t.Fatalf("without a rule: %+v", c)
	}
	if res, err := k.Run(ctx, id, "test", "ufw allow 22/tcp", nil); err != nil || res.Exit != 0 {
		t.Fatalf("allow 22/tcp: %v", err)
	}
	if c, err = s.CheckEnable(ctx, id, true); err != nil || !c.SSHAllowed {
		t.Fatalf("with allow 22/tcp: %+v %v", c, err)
	}

	off := security.PlanDisableUFW(false)
	if err := s.DisableUFW(ctx, id, off.Command); err != nil {
		t.Fatalf("disable: %v", err)
	}
	res, err := k.Run(ctx, id, "test", "ufw status; ufw show added", nil)
	if err != nil || !strings.Contains(string(res.Stdout), "Status: inactive") ||
		!strings.Contains(string(res.Stdout), "ufw allow 22/tcp\n") {
		t.Errorf("after disable: %v\n%s", err, res.Stdout)
	}
}
