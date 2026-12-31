// Package mobilecore is Davish's core for the phone app (ADR 0050), built
// with gomobile bind into an Android .aar or an iOS framework. It runs the
// same internal/app the desktop runs, without Wails: the phone's webview
// calls the desktop bindings by name through Call, and receives the events
// through the Events the native shell passes to Start.
//
// Only the types gomobile can bind appear here: strings, bools, errors and
// interfaces the Kotlin or Swift shell implements.
package mobilecore

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"davish/internal/app"
	"davish/internal/bridge"
	"davish/internal/lock"
	"davish/internal/store"
)

// Keyring keeps secrets in the phone's keystore (Android Keystore, iOS
// Keychain). Get and Delete must fail with the message KeyringNotFound
// when there is no such secret.
type Keyring interface {
	Set(service, user, secret string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

// KeyringNotFound is the error message Keyring.Get and Delete fail with
// when the secret does not exist; the error text needs only to contain it.
const KeyringNotFound = "davish: keyring: not found"

// Biometric unlocks the app lock with the phone's fingerprint or face.
// Authenticate blocks until the person passes or cancels.
//
// It also keeps the lock's data key where only that check reads it back
// (ADR 0055), so Face ID opens the app after the phone closed it: the
// Keychain with biometry access control on iOS, a Keystore key that needs
// BiometricPrompt on Android. The key travels as base64. LoadKey shows the
// sheet and blocks; it fails with VaultKeyGone in its message when the key
// is no longer there (the enrolled faces or fingers changed).
type Biometric interface {
	Available() bool
	Authenticate(reason string) error
	HasKey() bool
	SaveKey(keyBase64 string) error
	LoadKey(reason string) (string, error)
	DeleteKey() error
}

// VaultKeyGone is in LoadKey's error when the stored key is gone.
const VaultKeyGone = "davish: vault: gone"

// Events receives what the services emit, with the payload as JSON. It is
// called from background goroutines.
type Events interface {
	Emit(name, payloadJSON string)
}

var (
	mu      sync.Mutex
	current *core
)

// buildVersion is the app's version from wails.json, set by
// scripts/mobile-core.sh; Start uses it when the shell passes none (the iOS
// shell has no build step that could read it).
var buildVersion = "dev"

// buildStore names the app store this build is for, set by
// scripts/mobile-core.sh from DAVISH_STORE; empty is the project's own
// release. A store updates its apps itself, so the core does not.
var buildStore = ""

type core struct {
	app    *app.App
	calls  *bridge.Dispatcher
	cancel context.CancelFunc
}

// Start runs the core with its data under dataDir, the app's private
// folder. version is the app's, or empty for the one built in. device
// names the phone in the davish.app device list (its maker and model); a
// phone's host name is "localhost". It fails when the core already runs.
// bio may be nil.
func Start(dataDir, version, device string, kr Keyring, bio Biometric, ev Events) error {
	if kr == nil || ev == nil {
		return errors.New("mobilecore: keyring and events are required")
	}
	mu.Lock()
	defer mu.Unlock()
	if current != nil {
		return errors.New("mobilecore: already started")
	}
	if err := useDataDir(dataDir); err != nil {
		return err
	}
	if version == "" {
		version = buildVersion
	}
	opts := app.Options{Keyring: keyring{kr}, Events: events(ev), DeviceName: device, NoSelfUpdate: buildStore != ""}
	if bio != nil {
		opts.Biometric = biometric{bio}
	}
	a, err := app.NewWithOptions(version, opts)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	app.StartHeadless(ctx, a)
	// Startup and Shutdown are Wails' lifecycle, not bindings.
	current = &core{app: a, calls: bridge.New(a, app.ErrorFormatter(a), "Startup", "Shutdown"), cancel: cancel}
	return nil
}

// Call runs the binding method with argsJSON, a JSON array of its
// arguments, and returns its result as JSON. A failed call's error message
// is {"code","message"} JSON, as the desktop frontend gets from Wails.
func Call(method, argsJSON string) (string, error) {
	mu.Lock()
	c := current
	mu.Unlock()
	if c == nil {
		return "", errors.New(`{"code":"INTERNAL","message":"core not started"}`)
	}
	out, err := c.calls.Call(method, []byte(argsJSON))
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// Stop closes every connection and stops the core. Start may run again.
func Stop() {
	mu.Lock()
	c := current
	current = nil
	mu.Unlock()
	if c == nil {
		return
	}
	c.app.Shutdown(context.Background())
	c.cancel()
}

// useDataDir points the config, cache and temp folders that internal/app
// finds through the environment (os.UserConfigDir and friends) into the
// app's private folder: a phone app has no $HOME of its own.
func useDataDir(dir string) error {
	if dir == "" || !filepath.IsAbs(dir) {
		return fmt.Errorf("mobilecore: data folder %q is not an absolute path", dir)
	}
	env := map[string]string{
		"HOME":            dir,
		"XDG_CONFIG_HOME": filepath.Join(dir, "config"),
		"XDG_CACHE_HOME":  filepath.Join(dir, "cache"),
		"TMPDIR":          filepath.Join(dir, "tmp"),
	}
	for k, v := range env {
		if err := os.MkdirAll(v, 0o700); err != nil {
			return fmt.Errorf("mobilecore: create %s: %w", k, err)
		}
		if err := os.Setenv(k, v); err != nil {
			return fmt.Errorf("mobilecore: set %s: %w", k, err)
		}
	}
	return nil
}

// keyring adapts the shell's Keyring to store.Keyring.
type keyring struct{ k Keyring }

func (k keyring) Set(service, user, secret string) error { return k.k.Set(service, user, secret) }

func (k keyring) Get(service, user string) (string, error) {
	s, err := k.k.Get(service, user)
	return s, notFound(err)
}

func (k keyring) Delete(service, user string) error {
	return notFound(k.k.Delete(service, user))
}

// notFound turns the shell's "not found" into store.ErrNoSecret, as the
// desktop keychain does. A Java or Swift exception may reach Go with its
// class name in front of the message.
func notFound(err error) error {
	if err != nil && strings.Contains(err.Error(), KeyringNotFound) {
		return store.ErrNoSecret
	}
	return err
}

var _ lock.KeyVault = biometric{}

// biometric adapts the shell's Biometric to lock.Biometric; the sheet the
// phone shows cannot be canceled from here, like Touch ID.
type biometric struct{ b Biometric }

func (b biometric) Available() bool { return b.b.Available() }

func (b biometric) Authenticate(_ context.Context, reason string) error {
	return b.b.Authenticate(reason)
}

func (b biometric) HasKey() bool { return b.b.HasKey() }

func (b biometric) SaveKey(key []byte) error {
	return b.b.SaveKey(base64.StdEncoding.EncodeToString(key))
}

func (b biometric) LoadKey(_ context.Context, reason string) ([]byte, error) {
	s, err := b.b.LoadKey(reason)
	if err != nil {
		if strings.Contains(err.Error(), VaultKeyGone) {
			return nil, lock.ErrVaultGone
		}
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, lock.ErrVaultGone
	}
	return key, nil
}

func (b biometric) DeleteKey() error { return b.b.DeleteKey() }

// events sends each event to the shell as JSON. One that does not encode
// is dropped and logged, as a webview would drop it too.
func events(ev Events) func(string, any) {
	return func(name string, payload any) {
		b, err := json.Marshal(payload)
		if err != nil {
			slog.Warn("mobilecore: event not sent", "name", name, "err", err)
			return
		}
		ev.Emit(name, string(b))
	}
}
