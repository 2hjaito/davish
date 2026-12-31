//go:build integration

package access

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/testsshd"
)

func tidySh(t *testing.T, script string) string {
	t.Helper()
	compose := filepath.Join(testsshd.Root(), "test", "sshd", "compose.yml")
	out, err := exec.Command("docker", "compose", "-f", compose, "exec", "-T", "sshd", "sh", "-ec", script).CombinedOutput() //nolint:gosec // fixed test command
	if err != nil {
		t.Fatalf("exec in test sshd: %v\n%s", err, out)
	}
	return string(out)
}

// tidyLine clears only what taking our entries back left empty, and never
// widens anyone's rights (threat G4).
func TestTidyLineOnRealServer(t *testing.T) {
	t.Cleanup(func() { tidySh(t, `rm -rf /srv/tidy`) })
	tidySh(t, `rm -rf /srv/tidy && mkdir -p /srv/tidy/plain /srv/tidy/keepdef
# 1. Granted, then taken back: the ACL left is empty.
touch /srv/tidy/plain/f && chmod 640 /srv/tidy/plain/f
setfacl -m u:tester:rw /srv/tidy/plain/f && setfacl -x u:tester /srv/tidy/plain/f
setfacl -m d:u:tester:rX /srv/tidy/plain && setfacl -x d:u:tester /srv/tidy/plain
# 2. A mask narrowed after the grant (chmod g-w through the mask), then
#    our entry taken back without recomputing it: the group would widen.
touch /srv/tidy/narrow && chmod 664 /srv/tidy/narrow
setfacl -m u:tester:rw /srv/tidy/narrow && setfacl -m m::r /srv/tidy/narrow && setfacl -n -x u:tester /srv/tidy/narrow
# 3. A default ACL that still names someone.
setfacl -m d:u:sudoer:rX /srv/tidy/keepdef
# 4. Someone else's entry.
touch /srv/tidy/other && setfacl -m u:sudoer:r /srv/tidy/other`)
	before := map[string]string{}
	for _, p := range []string{"narrow", "keepdef", "other"} {
		before[p] = tidySh(t, `getfacl -cpE /srv/tidy/`+p)
	}

	tidySh(t, TidyACL(`/srv/tidy`))

	if got := tidySh(t, `getfacl -cpE /srv/tidy/plain/f /srv/tidy/plain | grep -E "^(mask|default)" || true`); strings.TrimSpace(got) != "" {
		t.Errorf("an empty ACL was left:\n%s", got)
	}
	if got := strings.TrimSpace(tidySh(t, `stat -c %a /srv/tidy/plain/f`)); got != "640" {
		t.Errorf("mode changed: %s", got)
	}
	for p, b := range before {
		if got := tidySh(t, `getfacl -cpE /srv/tidy/`+p); got != b {
			t.Errorf("%s changed:\n%s\n---\n%s", p, b, got)
		}
	}
}
