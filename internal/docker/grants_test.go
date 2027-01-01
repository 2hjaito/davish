package docker

import (
	"context"
	"slices"
	"strings"
	"testing"

	"davish/internal/audit"
)

func TestParseGrantReadsWhatGrantArgsWrites(t *testing.T) {
	for _, a := range GrantActions {
		args := strings.Join(GrantArgs(a, "web-1"), " ")
		got, name, ok := ParseGrant(args)
		if !ok || got != a || name != "web-1" {
			t.Errorf("ParseGrant(%q) = %q %q %v", args, got, name, ok)
		}
	}
	for _, s := range []string{
		"exec web-1", "run web-1", "inspect web-1", "rm web-1", "restart", "restart *",
		"logs --tail 10 --timestamps web-1", "restart web-1 other", "restart -f web-1",
	} {
		if _, _, ok := ParseGrant(s); ok {
			t.Errorf("ParseGrant(%q) accepted", s)
		}
	}
}

// The window runs exactly what a grant allows: the list and the logs.
func TestTheWindowRunsTheGrantedArguments(t *testing.T) {
	p := &plainRunner{res: audit.Result{Stdout: []byte("")}}
	s := New(p)
	s.avail["s"] = []Runtime{{Bin: "docker"}}
	_, _ = s.List(context.Background(), "s")
	_, _ = s.Logs(context.Background(), "s", "web-1")
	want := []string{
		strings.Join(append([]string{"docker"}, ListArgs()...), " "),
		strings.Join(append([]string{"docker"}, LogsArgs("web-1")...), " "),
	}
	for _, w := range want {
		found := slices.ContainsFunc(p.ran, func(r string) bool {
			return strings.ReplaceAll(r, "'", "") == w
		})
		if !found {
			t.Errorf("ran %q; want %q", p.ran, w)
		}
	}
}

// argsFake is a root with RunArgs, as sudo.Keeper is.
type argsFake struct {
	fakeRoot
	args [][]string
}

func (f *argsFake) RunArgs(_ context.Context, _, _ string, args []string, _ []byte) (audit.Result, error) {
	f.args = append(f.args, args)
	return f.res, f.err
}

// A refused socket runs the same command again as it is, not through
// sh -c, so a sudoers rule for one container matches it (ADR 0060).
func TestARefusedSocketRetriesWithArgs(t *testing.T) {
	p := &plainRunner{res: denied}
	s := New(p)
	s.avail["s"] = []Runtime{{Bin: "docker"}}
	r := &argsFake{fakeRoot: fakeRoot{res: audit.Result{}}}
	s.UseRoot(r)
	if err := s.Act(context.Background(), "s", "web-1", ActionRestart); err != nil {
		t.Fatalf("Act = %v", err)
	}
	if len(r.ran) != 0 || len(r.args) != 1 || strings.Join(r.args[0], " ") != "docker restart web-1" {
		t.Fatalf("lines %q args %q", r.ran, r.args)
	}
}
