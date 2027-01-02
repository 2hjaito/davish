package sudo

import (
	"context"
	"io"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/audit"
)

// fakeStreamer stands in for audit.Runner on a host that keeps a command
// running: it records the line and the input, and hands back a stream that
// prints nothing.
type fakeStreamer struct {
	line  string
	stdin []byte
	code  int
	// errText is what the command wrote on its error stream.
	errText string
}

func (f *fakeStreamer) Stream(_ context.Context, _, _, line string, stdin []byte) (*audit.Stream, error) {
	f.line, f.stdin = line, stdin
	pr, pw := io.Pipe()
	go func() { pw.Close() }() //nolint:errcheck,gosec // the command prints nothing
	tail := audit.NewTail(1024)
	_, _ = tail.Write([]byte(f.errText))
	return audit.NewStream(pr, tail, func() {}).
		WithExit(func() (int, error) { return f.code, nil }), nil
}

// A change that runs for minutes is started the same way a one-shot command
// is: as it is for a root login, through sudo without a password when sudo
// allows, and with the session's password otherwise — written once on the
// command's input and wiped when the command ends, never on a command line.
func TestStreamRunsAsRootTheSameWayRunDoes(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		uid     string
		policy  string
		want    string
		inStart string
	}{
		{"root login", "0", "password", "systemctl restart nginx", ""},
		{"sudo allows", "1000", "nopassword",
			`LC_ALL=C sudo -n -- sh -c 'systemctl restart nginx'`, ""},
		{"sudo asks", "1000", "password",
			`LC_ALL=C sudo -S -k -p '' -- sh -c 'systemctl restart nginx'`, secret},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeSudo{uid: tt.uid, policy: tt.policy, groups: "u sudo"}
			k := New(f)
			streams := &fakeStreamer{}
			k.UseStream(streams)
			if tt.inStart != "" {
				if err := k.SetPassword(ctx, "srv", []byte(secret)); err != nil {
					t.Fatal(err)
				}
			}
			st, err := k.Stream(ctx, "srv", "packages", "systemctl restart nginx", nil)
			if err != nil {
				t.Fatal(err)
			}
			if streams.line != tt.want {
				t.Errorf("line = %q; want %q", streams.line, tt.want)
			}
			if tt.inStart == "" && len(streams.stdin) != 0 {
				t.Errorf("input = %q; want none", streams.stdin)
			}
			if tt.inStart != "" {
				if !strings.HasPrefix(string(streams.stdin), secret+"\n") {
					t.Fatalf("input = %q; want the password on the command's own input", streams.stdin)
				}
				// The password is on no command line, as everywhere else.
				for _, l := range f.lines {
					if strings.Contains(l, secret) {
						t.Fatalf("password on a command line: %s", l)
					}
				}
			}
			if _, err := st.Wait(); err != nil {
				t.Fatal(err)
			}
			// Wiped once the command ended: nothing keeps it afterwards.
			if tt.inStart != "" {
				for i, b := range streams.stdin {
					if b != 0 {
						t.Fatalf("input byte %d is still %q after the command ended", i, b)
					}
				}
			}
		})
	}
}

// sudo asking for a password it has not been given starts nothing, as Run
// does: the UI asks, then calls again.
func TestStreamAsksForThePasswordBeforeStartingAnything(t *testing.T) {
	f := &fakeSudo{uid: "1000", policy: "password", groups: "u sudo"}
	k := New(f)
	streams := &fakeStreamer{}
	k.UseStream(streams)

	if _, err := k.Stream(context.Background(), "srv", "packages", "apt-get upgrade", nil); code(err) != apperr.SudoPasswordRequired {
		t.Fatalf("code = %q, %v; want SUDO_PASSWORD_REQUIRED", code(err), err)
	}
	if streams.line != "" {
		t.Errorf("started %q; nothing may run before the password is there", streams.line)
	}
}

// A login that may not use sudo at all is told so, and nothing runs.
func TestStreamWithoutSudoSaysWhy(t *testing.T) {
	f := &fakeSudo{uid: "1000", policy: "none"}
	k := New(f)
	streams := &fakeStreamer{}
	k.UseStream(streams)

	if _, err := k.Stream(context.Background(), "srv", "packages", "apt-get upgrade", nil); code(err) != apperr.CmdNeedsRoot {
		t.Fatalf("code = %q, %v; want CMD_NEEDS_ROOT", code(err), err)
	}
	if streams.line != "" {
		t.Errorf("started %q", streams.line)
	}
}

// Without a runner that can keep a command running, Stream says so instead of
// pretending the host can.
func TestStreamWithoutARunner(t *testing.T) {
	k := New(&fakeSudo{uid: "0"})
	if _, err := k.Stream(context.Background(), "srv", "packages", "apt-get upgrade", nil); code(err) != apperr.CmdFailed {
		t.Errorf("code = %q, %v; want CMD_FAILED", code(err), err)
	}
}
