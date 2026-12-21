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
	run := audit.NewRunner(m, audit.New(discard{}))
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
