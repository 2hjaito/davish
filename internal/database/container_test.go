package database

import (
	"context"
	"testing"

	"davish/internal/audit"
)

type probeRun struct{ out string }

func (p probeRun) RunInput(context.Context, string, string, string, []byte) (audit.Result, error) {
	return audit.Result{Stdout: []byte(p.out)}, nil
}

// A server installed from packages has the postgres system user; one in a
// container answers on the port and has no user at all. That difference is
// what the app says out loud instead of offering sudo -u postgres (#676).
func TestInContainer(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want bool
	}{
		{"container", "USER\nno\nPORT\n1\n", true},
		{"installed", "USER\nyes\nPORT\n1\n", false},
		{"no user and no port", "USER\nno\nPORT\n0\n", false},
		{"nothing listened", "USER\nno\nPORT\n", false},
	}
	for _, tt := range tests {
		s := &Service{run: probeRun{out: tt.out}}
		if got := s.inContainer(context.Background(), "s", Postgres); got != tt.want {
			t.Errorf("%s: inContainer = %v; want %v", tt.name, got, tt.want)
		}
	}
	// An engine with no probe never claims to be a container.
	s := &Service{run: probeRun{out: "USER\nno\nPORT\n1\n"}}
	if s.inContainer(context.Background(), "s", "sqlite") {
		t.Error("sqlite reported as a container")
	}
}
