package ports

import (
	"context"
	"testing"

	"davish/internal/audit"
	"davish/internal/sudo"
)

// A socket of another user comes back nameless without root, and that is the
// case the Ports app offers "View with sudo" for (#675): the read says what it
// missed, and what sudo would do.
func TestListSaysWhatRootWouldAdd(t *testing.T) {
	out := `1000
State  Recv-Q Send-Q Local Address:Port  Peer Address:Port Process
LISTEN 0      511          0.0.0.0:80         0.0.0.0:*     users:(("nginx",pid=1234,fd=6))
LISTEN 0      128             [::]:22            [::]:*
` + sep + `
` + fwSep + `
`
	l := &Lister{run: fakeRun{out: out}, root: fakeRoot{state: sudo.Password}}
	list, err := l.List(context.Background(), "s")
	if err != nil {
		t.Fatal(err)
	}
	if list.Root {
		t.Error("uid 1000 reported as root")
	}
	if !list.NeedsRoot || !list.CanSudo {
		t.Fatalf("needsRoot = %v, canSudo = %v; want true, true", list.NeedsRoot, list.CanSudo)
	}
	if list.SudoRead == "" {
		t.Error("no command for the prompt")
	}

	// A user without sudo is told what is missing, but gets nothing to click.
	l = &Lister{run: fakeRun{out: out}, root: fakeRoot{state: sudo.None}}
	list, err = l.List(context.Background(), "s")
	if err != nil {
		t.Fatal(err)
	}
	if !list.NeedsRoot || list.CanSudo {
		t.Fatalf("needsRoot = %v, canSudo = %v; want true, false", list.NeedsRoot, list.CanSudo)
	}
	if list.SudoRead != "" {
		t.Error("a user without sudo was offered a command")
	}

	// A server read as root needs nothing more.
	l = &Lister{run: fakeRun{out: `0
State  Recv-Q Send-Q Local Address:Port  Peer Address:Port Process
LISTEN 0      511          0.0.0.0:80         0.0.0.0:*     users:(("nginx",pid=1234,fd=6))
` + sep + `
` + fwSep + `
`}, root: fakeRoot{state: sudo.NoPassword}}
	list, err = l.List(context.Background(), "s")
	if err != nil {
		t.Fatal(err)
	}
	if list.NeedsRoot || !list.Root {
		t.Fatalf("needsRoot = %v, root = %v; want false, true", list.NeedsRoot, list.Root)
	}
}

type fakeRun struct{ out string }

func (f fakeRun) RunLine(context.Context, string, string, string) (audit.Result, error) {
	return audit.Result{Stdout: []byte(f.out)}, nil
}

func (f fakeRun) Run(ctx context.Context, id, app, line string, stdin []byte) (audit.Result, error) {
	return f.RunLine(ctx, id, app, line)
}

type fakeRoot struct{ state string }

func (f fakeRoot) Run(context.Context, string, string, string, []byte) (audit.Result, error) {
	return audit.Result{}, nil
}

func (f fakeRoot) State(context.Context, string) (string, error) { return f.state, nil }
