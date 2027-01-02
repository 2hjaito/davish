package conn

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"

	"davish/internal/apperr"
	"davish/internal/platform"
	"davish/internal/store"
)

// wslManager wires a manager whose WSL distribution list is a fake, so the
// WSL path can be tested on a machine that has no wsl.exe.
func wslManager(t *testing.T, list func(context.Context) ([]string, error)) (*Manager, *statusLog) {
	t.Helper()
	log := &statusLog{}
	m := NewManager(
		oneServer{ID: "w", Name: "Ubuntu", Kind: store.KindWSL, WSLDistro: "Ubuntu-22.04"},
		passphraseOnly(""),
		NewHostKeys(filepath.Join(t.TempDir(), "known_hosts")),
		log,
		slog.New(slog.DiscardHandler),
		Options{ListWSL: list},
	)
	t.Cleanup(m.Close)
	return m, log
}

func codeOfErr(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

// Opening a WSL distribution logs in to nothing: the distribution is on this
// computer, so the server counts as open at once, with Linux as its system and
// a logo taken from its name.
func TestConnectWSLNeedsNoLogin(t *testing.T) {
	m, log := wslManager(t, func(context.Context) ([]string, error) {
		return []string{"Debian", "Ubuntu-22.04"}, nil
	})
	ctx := context.Background()
	if err := m.Connect(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	if got := m.State("w"); got != StateConnected {
		t.Errorf("State = %q, want connected", got)
	}
	if got := m.Platform("w"); got != platform.Linux {
		t.Errorf("Platform = %q, want linux", got)
	}
	st := log.last()
	if st == nil || st.State != StateConnected || st.Distro != "ubuntu" {
		t.Errorf("conn:status = %+v; want connected with the ubuntu logo", st)
	}
	// Connecting again is not an error, and does not connect twice.
	if err := m.Connect(ctx, "w"); err != nil {
		t.Errorf("second Connect: %v", err)
	}
}

// The command seam: a WSL host hands out a shell, not an SSH client.
func TestWSLHostHandsOutAShellNotAClient(t *testing.T) {
	ctx := context.Background()
	m, _ := wslManager(t, func(context.Context) ([]string, error) {
		return []string{"Ubuntu-22.04"}, nil
	})
	if err := m.Connect(ctx, "w"); err != nil {
		t.Fatal(err)
	}
	sh, err := m.Shell("w")
	if err != nil || sh == nil {
		t.Fatalf("Shell() = %v, %v; want a shell", sh, err)
	}
	// Everything that needs a login says what is missing instead of failing
	// later on a nil client.
	if _, err := m.Client("w"); codeOfErr(err) != apperr.WSLNoSSH {
		t.Errorf("Client() err = %v; want WSL_NO_SSH", err)
	}
	if _, err := m.SFTP("w"); codeOfErr(err) != apperr.WSLNoSSH {
		t.Errorf("SFTP() err = %v; want WSL_NO_SSH", err)
	}
	m.Disconnect("w")
	if got := m.State("w"); got != StateDisconnected {
		t.Errorf("State after Disconnect = %q, want disconnected", got)
	}
	if _, err := m.Shell("w"); codeOfErr(err) != apperr.ConnNotConnected {
		t.Errorf("Shell() after Disconnect = %v; want CONN_NOT_CONNECTED", err)
	}
}

// A distribution that wsl.exe no longer lists (renamed, unregistered) is a
// failure the dialog can name, not a first command that goes nowhere.
func TestConnectWSLNamesAMissingDistribution(t *testing.T) {
	m, log := wslManager(t, func(context.Context) ([]string, error) {
		return []string{"Debian"}, nil
	})
	err := m.Connect(context.Background(), "w")
	if codeOfErr(err) != apperr.WSLDistroMissing {
		t.Fatalf("err = %v; want WSL_DISTRO_MISSING", err)
	}
	if got := m.State("w"); got != StateFailed {
		t.Errorf("State = %q, want failed", got)
	}
	st := log.last()
	if st == nil || st.State != StateFailed || st.Error == nil || st.Error.Code != apperr.WSLDistroMissing {
		t.Errorf("conn:status = %+v; want failed with WSL_DISTRO_MISSING", st)
	}
}

// On a computer that cannot run wsl.exe (this build is not Windows) the
// answer is the same kind of error, with the reason.
func TestConnectWSLWithoutWSL(t *testing.T) {
	m, log := wslManager(t, func(context.Context) ([]string, error) {
		return nil, apperr.New(apperr.WSLUnavailable, "WSL needs Windows, and this is linux")
	})
	if err := m.Connect(context.Background(), "w"); codeOfErr(err) != apperr.WSLUnavailable {
		t.Fatalf("err = %v; want WSL_UNAVAILABLE", err)
	}
	if st := log.last(); st == nil || st.Error == nil || st.Error.Code != apperr.WSLUnavailable {
		t.Errorf("conn:status = %+v; want WSL_UNAVAILABLE", st)
	}
}

// last is the most recent conn:status recorded.
func (l *statusLog) last() *Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.got) == 0 {
		return nil
	}
	st := l.got[len(l.got)-1]
	return &st
}
