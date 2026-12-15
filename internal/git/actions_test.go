package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestNewActionsKey(t *testing.T) {
	k, err := NewActionsKey("acme/shop")
	if err != nil {
		t.Fatal(err)
	}
	pub, comment, options, rest, err := ssh.ParseAuthorizedKey([]byte(k.AuthorizedLine))
	if err != nil || len(rest) != 0 {
		t.Fatalf("line %q: %v", k.AuthorizedLine, err)
	}
	if comment != "davish-actions:acme/shop" || len(options) != 1 || options[0] != "restrict" || pub.Type() != ssh.KeyAlgoED25519 {
		t.Fatalf("comment %q, options %v, type %s", comment, options, pub.Type())
	}
	signer, err := ssh.ParsePrivateKey([]byte(k.Private))
	if err != nil {
		t.Fatal(err)
	}
	if string(signer.PublicKey().Marshal()) != string(pub.Marshal()) {
		t.Fatal("the private key is not the line's")
	}
	for _, bad := range []string{"", "shop", "a/b/c", "../x", "a/..", "a b/c", "a/c;rm"} {
		if _, err := NewActionsKey(bad); err == nil {
			t.Errorf("repo %q was taken", bad)
		}
	}
}

func TestAddKeyLineTakesOnlyItsOwnLines(t *testing.T) {
	k, _ := NewActionsKey("acme/shop")
	if _, err := AddKeyLine(k.AuthorizedLine); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"ssh-ed25519 AAAA x", "restrict ssh-ed25519 AAAA x\nssh-rsa B", "restrict ssh-ed25519 AAAA it's"} {
		if _, err := AddKeyLine(bad); err == nil {
			t.Errorf("line %q was taken", bad)
		}
	}
}

func TestWorkflowGolden(t *testing.T) {
	got, err := Workflow(WorkflowInput{Branch: "main", Dir: "/srv/shop app", Steps: []Step{
		{Label: "Pull", Command: "git pull --ff-only"},
		{Command: "# skipped"},
		{Label: "Build", Command: "npm ci && npm run build"},
		{Label: "Restart", Command: "pm2 restart shop"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "deploy.yml.golden")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden) //nolint:gosec // a fixed test file
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("workflow differs from %s:\n%s", golden, got)
	}
	for _, must := range []string{"StrictHostKeyChecking=yes", "permissions: {}", "branches: [main]", "${{ secrets.DAVISH_SSH_KEY }}"} {
		if !strings.Contains(got, must) {
			t.Errorf("workflow lacks %q", must)
		}
	}
	if strings.Contains(got, "uses:") || strings.Contains(got, "StrictHostKeyChecking=no") {
		t.Error("the workflow uses an action or skips the host key check")
	}
	for _, in := range []WorkflowInput{
		{Branch: "-x", Dir: "/srv/a", Steps: []Step{{Command: "true"}}},
		{Branch: "main", Dir: "relative", Steps: []Step{{Command: "true"}}},
		{Branch: "main", Dir: "/srv/a", Steps: []Step{{Command: "DAVISH_DEPLOY_END"}}},
		{Branch: "main", Dir: "/srv/a", Steps: []Step{{Command: "a\nb"}}},
		{Branch: "main", Dir: "/srv/a"},
		{Branch: "main", Dir: "/srv/a", Steps: []Step{{Command: "echo ${{ secrets.DAVISH_SSH_KEY }}"}}},
	} {
		if _, err := Workflow(in); err == nil {
			t.Errorf("%+v was taken", in)
		}
	}
}
