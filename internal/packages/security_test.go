package packages

import (
	"context"
	"strings"
	"testing"

	"davish/internal/audit"
	"davish/internal/events"
)

// aptUpdates answers Inventory's apt commands; updates is the apt list output.
type aptUpdates struct {
	updates string
}

func (a *aptUpdates) RunLine(_ context.Context, _, _, line string) (audit.Result, error) {
	switch {
	case strings.Contains(line, "command -v"):
		return audit.Result{Stdout: []byte("apt-get\nID=ubuntu\n")}, nil
	case strings.Contains(line, "dpkg-query"):
		return audit.Result{Stdout: []byte(
			"ii \topenssl\t1.0\t1\tssl\n" +
				"ii \tcurl\t1.0\t1\tcurl\n" +
				"ii \tnginx\t1.0\t1\tweb\n",
		)}, nil
	case strings.Contains(line, "apt list"):
		return audit.Result{Stdout: []byte(a.updates)}, nil
	case strings.Contains(line, "date +%s"):
		return audit.Result{Stdout: []byte("1761600000\n1761596400\n")}, nil
	}
	return audit.Result{}, nil
}

func aptSecurity(names ...string) string {
	var b strings.Builder
	for _, n := range names {
		b.WriteString(n)
		b.WriteString("/noble-security 1.1 amd64 [upgradable from: 1.0]\n")
	}
	return b.String()
}

type notes struct {
	got []struct {
		name string
		p    any
	}
}

func (n *notes) Emit(name string, p any) {
	n.got = append(n.got, struct {
		name string
		p    any
	}{name, p})
}

func TestSecurityAlertsFollowTheCount(t *testing.T) {
	run := &aptUpdates{updates: aptSecurity("openssl", "curl", "nginx")}
	rec := &notes{}
	s := New(run, rec)
	ctx := context.Background()
	id := "srv:security-updates"

	if err := s.CheckSecurity(ctx, "srv"); err != nil {
		t.Fatal(err)
	}
	if len(rec.got) != 1 || rec.got[0].name != events.NotifyNew {
		t.Fatalf("after 3: %+v", rec.got)
	}
	a, ok := rec.got[0].p.(Alert)
	if !ok || a.ID != id || a.Value != 3 || a.Kind != AlertSecurityUpdates {
		t.Fatalf("alert for 3 = %+v", rec.got[0].p)
	}

	run.updates = aptSecurity("openssl")
	if _, err := s.Inventory(ctx, "srv"); err != nil {
		t.Fatal(err)
	}
	if len(rec.got) != 2 || rec.got[1].name != events.NotifyNew {
		t.Fatalf("after 1: %+v", rec.got)
	}
	a, ok = rec.got[1].p.(Alert)
	if !ok || a.ID != id || a.Value != 1 {
		t.Fatalf("alert for 1 = %+v", rec.got[1].p)
	}

	run.updates = ""
	if _, err := s.Inventory(ctx, "srv"); err != nil {
		t.Fatal(err)
	}
	if len(rec.got) != 3 || rec.got[2].name != events.NotifyClear {
		t.Fatalf("after 0: %+v", rec.got)
	}
	c, ok := rec.got[2].p.(Clear)
	if !ok || c.ID != id {
		t.Fatalf("clear = %+v", rec.got[2].p)
	}

	if _, err := s.Inventory(ctx, "srv"); err != nil {
		t.Fatal(err)
	}
	if len(rec.got) != 3 {
		t.Fatalf("repeated 0 emitted %+v", rec.got[3:])
	}

	run.updates = aptSecurity("openssl", "curl")
	if err := s.CheckSecurity(ctx, "srv"); err != nil {
		t.Fatal(err)
	}
	if len(rec.got) != 4 || rec.got[3].name != events.NotifyNew {
		t.Fatalf("after 2 again: %+v", rec.got)
	}
	a, ok = rec.got[3].p.(Alert)
	if !ok || a.ID != id || a.Value != 2 {
		t.Fatalf("alert for 2 = %+v", rec.got[3].p)
	}
}
