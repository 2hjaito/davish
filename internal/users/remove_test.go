package users

import (
	"strings"
	"testing"
)

func TestParseRemoval(t *testing.T) {
	var out strings.Builder
	out.WriteString("H\t/home/hood\nF\t12\t40960\nP\t812 sleep\nP\t813 bash\nC\tyes\nD\tyes\n")
	for i := 0; i < 22; i++ {
		out.WriteString("O\t/srv/x/" + strings.Repeat("a", i+1) + "\n")
	}
	r := ParseRemoval([]byte(out.String()))
	if r.Home != "/home/hood" || r.HomeFiles != 12 || r.HomeBytes != 40960 || len(r.Processes) != 2 || !r.Crontab || !r.Davish {
		t.Errorf("%+v", r)
	}
	if len(r.Elsewhere) != 20 || !r.More {
		t.Errorf("elsewhere %d more %v", len(r.Elsewhere), r.More)
	}
	if r := ParseRemoval([]byte("H\t/home/x\nF\t-1\t0\n")); r.HomeFiles != -1 || r.Crontab || r.Davish || r.Processes == nil {
		t.Errorf("empty %+v", r)
	}
}

// The listing and the removal pick the home the same way (INCIDENT-296
// rule 1), and the home is removed only when asked.
func TestRemoveLineSharesTheHomeCheck(t *testing.T) {
	home := `[ -d "$h" ] && [ ! -L "$h" ] && [ "$(stat -c %u "$h")" = "$uid" ]`
	if !strings.Contains(removalReadLine("hood"), home) || !strings.Contains(removeLine("hood", Current{}, true), home) {
		t.Error("the listing and the removal do not share the home check")
	}
	if strings.Contains(removeLine("hood", Current{}, false), "rm -r") {
		t.Error("the home is removed when it should be kept")
	}
	l := removeLine("hood", Current{}, true)
	if strings.Contains(l, "userdel -r") || !strings.Contains(l, "rm -r --one-file-system --") {
		t.Error("the home must go by the checked rm, not userdel -r")
	}
	if strings.Index(l, "DAVISH_SELF") > strings.Index(l, "setfacl") && strings.Contains(l, "setfacl") {
		t.Error("the self check comes after a change")
	}
}
