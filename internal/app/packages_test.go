package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"davish/internal/apperr"
	"davish/internal/lock"
)

// A locked app refuses before it reaches the server, as every binding does:
// running a change on a distribution must not slip past the lock.
func TestPackagesRunChecksTheLockFirst(t *testing.T) {
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	a := &App{ctx: context.Background(), log: log,
		lock: lock.New(lockedKeyring{}, nil, nil, log, nil, lock.Options{})}
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panics before the lock check: %v", r)
			}
		}()
		_, err = a.PackagesRun("wsl", "apt", "refresh", nil, false)
	}()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.AppLocked {
		t.Fatalf("err = %v; want APP_LOCKED", err)
	}
}

// Stopping a change is a binding like the others: a locked app stops nothing,
// and says why rather than reaching the host.
func TestPackagesStopChecksTheLockFirst(t *testing.T) {
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	a := &App{ctx: context.Background(), log: log,
		lock: lock.New(lockedKeyring{}, nil, nil, log, nil, lock.Options{})}
	_, err := a.PackagesStop("wsl")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.AppLocked {
		t.Fatalf("err = %v; want APP_LOCKED", err)
	}
}

// Playing a removal is a read of the host like any other, and a locked app
// reaches no host at all.
func TestPackagesPreviewChecksTheLockFirst(t *testing.T) {
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	a := &App{ctx: context.Background(), log: log,
		lock: lock.New(lockedKeyring{}, nil, nil, log, nil, lock.Options{})}
	_, err := a.PackagesPreview("wsl", "apt", "remove", []string{"nginx"})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.AppLocked {
		t.Fatalf("err = %v; want APP_LOCKED", err)
	}
}
