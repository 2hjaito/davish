//go:build integration

package git_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/git"
	"davish/internal/testsshd"
)

// The whole "Deploy on push" flow on the test server: the plan reads the
// GitHub repo from origin; the workflow is written once, refused a second
// time, replaced when asked; the key goes into tester's real
// authorized_keys and comes out again, every other line kept, the login
// still working.
func TestActionsFlow(t *testing.T) {
	ctx := context.Background()
	m, id := testsshd.Connect(t)
	s := git.New(audit.NewRunner(audit.SSHSource(m), audit.New(discard{})))
	dir := "/tmp/davish-actions-repo"
	testsshd.Run(t, m, id, "rm -rf "+dir+" && git init -q "+dir+" && git -C "+dir+" remote add origin https://github.com/acme/shop.git")
	t.Cleanup(func() { testsshd.Run(t, m, id, "rm -rf "+dir) })

	plan, err := s.PlanActions(ctx, id, dir, "main", []git.Step{{Command: "git pull --ff-only"}}, "203.0.113.7", 22, "tester",
		[]string{"203.0.113.7 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Repo != "acme/shop" || plan.WorkflowExists || len(plan.Secrets) != 5 || plan.Secrets[0].Name != "DAVISH_SSH_KEY" ||
		!strings.Contains(plan.Secrets[0].Value, "OPENSSH PRIVATE KEY") {
		t.Fatalf("plan = %+v", plan)
	}
	if err := s.WriteWorkflow(ctx, id, dir, plan.Workflow, false); err != nil {
		t.Fatal(err)
	}
	var ae *apperr.Error
	if err := s.WriteWorkflow(ctx, id, dir, plan.Workflow, false); !errors.As(err, &ae) || ae.Code != apperr.FSExists {
		t.Fatalf("second write = %v, want FS_EXISTS", err)
	}
	if err := s.WriteWorkflow(ctx, id, dir, plan.Workflow+"# again\n", true); err != nil {
		t.Fatal(err)
	}
	if got := testsshd.Run(t, m, id, "tail -n 1 "+dir+"/.github/workflows/deploy.yml"); got != "# again" {
		t.Fatalf("replaced file ends with %q", got)
	}

	before := testsshd.Run(t, m, id, `cat "$HOME/.ssh/authorized_keys"`)
	if err := s.AddActionsKey(ctx, id, plan.AuthorizedLine); err != nil {
		t.Fatal(err)
	}
	listed, err := s.ActionsKeys(ctx, id, "acme/shop")
	if err != nil || len(listed) != 1 || !strings.HasSuffix(listed[0], "davish-actions:acme/shop") {
		t.Fatalf("listed = %v, %v", listed, err)
	}
	if err := s.RemoveActionsKeys(ctx, id, "acme/shop", nil); !errors.As(err, &ae) || ae.Code != apperr.FSStale {
		t.Fatalf("remove with a stale list = %v, want FS_STALE", err)
	}
	if err := s.RemoveActionsKeys(ctx, id, "acme/shop", listed); err != nil {
		t.Fatal(err)
	}
	if after := testsshd.Run(t, m, id, `cat "$HOME/.ssh/authorized_keys"`); after != before {
		t.Fatalf("authorized_keys after:\n%s\nbefore:\n%s", after, before)
	}
	m2, id2 := testsshd.Connect(t)
	if got := testsshd.Run(t, m2, id2, "echo still-in"); got != "still-in" {
		t.Fatal("the login stopped working")
	}
}
