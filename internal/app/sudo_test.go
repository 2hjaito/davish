package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"davish/internal/apperr"
	"davish/internal/lock"
	"davish/internal/store"
)

// "Type sudo passwords in Davish" off must hold in the backend too, not
// only in the dialog: no password is taken, and none is sent to a server.
func TestSudoSetPasswordRefusedWhenSwitchIsOff(t *testing.T) {
	log := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	a := &App{settings: store.NewSettings(t.TempDir(), log), lock: &lock.Service{}}
	if err := a.settings.Set("settings", `{"sudoPrompt":false,"lockAfter":15}`); err != nil {
		t.Fatal(err)
	}
	err := a.SudoSetPassword("srv", "hunter2")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.InvalidInput {
		t.Fatalf("err = %v; want INVALID_INPUT", err)
	}
}

// lockedKeyring holds a lock password, so a lock built on it starts locked.
type lockedKeyring struct{}

func (lockedKeyring) Set(string, string, string) error   { return nil }
func (lockedKeyring) Get(string, string) (string, error) { return "set", nil }
func (lockedKeyring) Delete(string, string) error        { return nil }

// A locked app answers APP_LOCKED before it reads anything, as every
// binding does: an App holding only its context, lock and log is enough.
func TestSudoSetPasswordChecksTheLockFirst(t *testing.T) {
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
		err = a.SudoSetPassword("srv", "hunter2")
	}()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.AppLocked {
		t.Fatalf("err = %v; want APP_LOCKED", err)
	}
}
