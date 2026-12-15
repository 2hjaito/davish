//go:build integration

package git

import (
	"strings"
	"testing"

	"davish/internal/shellx"
	"davish/internal/testsshd"
)

// The real commands on a real authorized_keys-like file (INCIDENT-296):
// adding appends one line; listing and removing take only the lines whose
// last field is exactly the repo's comment, never a look-alike, a comment
// in the middle of a line or a line commented out; the file keeps its inode
// and mode; a link is refused.
func TestActionsKeyLinesOnARealFile(t *testing.T) {
	m, id := testsshd.Connect(t)
	file := "/tmp/davish-ak-test"
	q := shellx.Quote(file)
	t.Cleanup(func() { testsshd.Run(t, m, id, "rm -f "+q+" /tmp/davish-ak-link /tmp/davish-ak-target") })
	keep := []string{
		"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKeepMe1 me@laptop",
		"restrict ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKeepMe2 davish-actions:acme/shop-old",
		"restrict ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKeepMe3 davish-actions:acme/other",
		"# restrict ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKeepMe4 davish-actions:acme/shop-x",
		`command="echo davish-actions:acme/shop" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKeepMe5 ops`,
	}
	testsshd.Run(t, m, id, "printf '%s\\n' "+shellx.Quote(strings.Join(keep, "\n"))+" > "+q+" && chmod 640 "+q)
	before := testsshd.Run(t, m, id, "stat -c '%i %a' "+q)

	k, err := NewActionsKey("acme/shop")
	if err != nil {
		t.Fatal(err)
	}
	add, err := addKeyLine(q, k.AuthorizedLine)
	if err != nil {
		t.Fatal(err)
	}
	testsshd.Run(t, m, id, add)
	testsshd.Run(t, m, id, add) // twice: both are listed and both go

	list, _ := listKeysLine(q, "acme/shop")
	listed := testsshd.Run(t, m, id, list)
	if n := strings.Count(listed, "davish-actions:acme/shop"); n != 2 || strings.Contains(listed, "KeepMe") {
		t.Fatalf("listed:\n%s", listed)
	}

	rm, _ := removeKeysLine(q, "acme/shop")
	testsshd.Run(t, m, id, rm)
	after := testsshd.Run(t, m, id, "cat "+q)
	if after != strings.Join(keep, "\n") {
		t.Fatalf("after removing:\n%s\nwant:\n%s", after, strings.Join(keep, "\n"))
	}
	if got := testsshd.Run(t, m, id, "stat -c '%i %a' "+q); got != before {
		t.Fatalf("inode and mode %s, were %s", got, before)
	}

	// A link is refused, and what it points to is left alone.
	testsshd.Run(t, m, id, "echo target > /tmp/davish-ak-target && ln -sf /tmp/davish-ak-target /tmp/davish-ak-link")
	link := shellx.Quote("/tmp/davish-ak-link")
	addLink, _ := addKeyLine(link, k.AuthorizedLine)
	rmLink, _ := removeKeysLine(link, "acme/shop")
	codes := testsshd.Run(t, m, id, "( "+addLink+" ) 2>/dev/null; echo $?; ( "+rmLink+" ) 2>/dev/null; echo $?")
	if codes != "3\n3" {
		t.Fatalf("exit codes for a link: %q, want 3 and 3", codes)
	}
	if got := testsshd.Run(t, m, id, "cat /tmp/davish-ak-target"); got != "target" {
		t.Fatalf("the link's target changed: %q", got)
	}
}
