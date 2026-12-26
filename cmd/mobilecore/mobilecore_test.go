package mobilecore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sync"
	"testing"

	"davish/internal/store"
)

type fakeKeyring struct {
	mu sync.Mutex
	m  map[string]string
}

func (k *fakeKeyring) Set(service, user, secret string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.m[service+"\x00"+user] = secret
	return nil
}

func (k *fakeKeyring) Get(service, user string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	s, ok := k.m[service+"\x00"+user]
	if !ok {
		return "", errors.New("java.lang.Exception: " + KeyringNotFound)
	}
	return s, nil
}

func (k *fakeKeyring) Delete(service, user string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, ok := k.m[service+"\x00"+user]; !ok {
		return errors.New(KeyringNotFound)
	}
	delete(k.m, service+"\x00"+user)
	return nil
}

type fakeEvents struct {
	mu    sync.Mutex
	names []string
}

func (e *fakeEvents) Emit(name, payloadJSON string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !json.Valid([]byte(payloadJSON)) {
		panic("event " + name + " is not JSON: " + payloadJSON)
	}
	e.names = append(e.names, name)
}

func start(t *testing.T) string {
	t.Helper()
	// Windows finds the config folder through %AppData%, which Start does
	// not move: the test would write into the real one. Phones are Unix.
	if runtime.GOOS == "windows" {
		t.Skip("the phone core runs on Android and iOS")
	}
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "TMPDIR"} {
		t.Setenv(k, os.Getenv(k))
	}
	dir := t.TempDir()
	if err := Start(dir, "9.9.9", "Pixel 9", &fakeKeyring{m: map[string]string{}}, nil, &fakeEvents{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(Stop)
	return dir
}

func errCode(t *testing.T, err error) string {
	t.Helper()
	var p struct{ Code string }
	if err == nil || json.Unmarshal([]byte(err.Error()), &p) != nil {
		t.Fatalf("err = %v, want {code,message} JSON", err)
	}
	return p.Code
}

func TestStartCallStop(t *testing.T) {
	dir := start(t)
	got, err := Call("UpdateVersion", "[]")
	if err != nil || got != `"9.9.9"` {
		t.Fatalf("UpdateVersion = %s, %v", got, err)
	}
	// The data lives in the app's folder, not the real home.
	if _, err := os.Stat(filepath.Join(dir, "config")); err != nil {
		t.Fatal(err)
	}
	if got, err := Call("ListServers", "[]"); err != nil || got != "[]" && got != "null" {
		t.Fatalf("ListServers = %s, %v", got, err)
	}
	if err := Start(t.TempDir(), "1", "", &fakeKeyring{m: map[string]string{}}, nil, &fakeEvents{}); err == nil {
		t.Fatal("second Start succeeded")
	}
	// Native dialogs answer DESKTOP_ONLY instead of aborting the process.
	if _, err := Call("TransferPickFolder", `["x"]`); errCode(t, err) != "DESKTOP_ONLY" {
		t.Fatalf("TransferPickFolder: %v", err)
	}
	if _, err := Call("NoSuchMethod", "[]"); errCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("NoSuchMethod: %v", err)
	}
	if _, err := Call("Startup", "[null]"); errCode(t, err) != "INVALID_INPUT" {
		t.Fatalf("Startup is callable: %v", err)
	}
	Stop()
	if _, err := Call("UpdateVersion", "[]"); errCode(t, err) != "INTERNAL" {
		t.Fatalf("Call after Stop: %v", err)
	}
	Stop() // twice is fine
}

func TestStartNeedsAbsoluteDir(t *testing.T) {
	if err := Start("relative", "1", "", &fakeKeyring{m: map[string]string{}}, nil, &fakeEvents{}); err == nil {
		Stop()
		t.Fatal("relative data folder accepted")
	}
}

func TestKeyringNotFoundIsNoSecret(t *testing.T) {
	k := keyring{&fakeKeyring{m: map[string]string{}}}
	if _, err := k.Get("s", "u"); !errors.Is(err, store.ErrNoSecret) {
		t.Fatalf("Get: err = %v, want store.ErrNoSecret", err)
	}
	if err := k.Delete("s", "u"); !errors.Is(err, store.ErrNoSecret) {
		t.Fatalf("Delete: err = %v, want store.ErrNoSecret", err)
	}
	if err := k.Set("s", "u", "x"); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Get("s", "u"); got != "x" || err != nil {
		t.Fatalf("Get = %q, %v", got, err)
	}
}

// The phone can call exactly what the desktop frontend calls: the methods
// Wails generated in App.d.ts.
func TestBindingsMatchWails(t *testing.T) {
	start(t)
	b, err := os.ReadFile("../../frontend/wailsjs/go/app/App.d.ts")
	if err != nil {
		t.Skip("no generated bindings:", err)
	}
	var want []string
	for _, m := range regexp.MustCompile(`export function (\w+)\(`).FindAllSubmatch(b, -1) {
		want = append(want, string(m[1]))
	}
	slices.Sort(want)
	mu.Lock()
	got := current.calls.Methods()
	mu.Unlock()
	if !slices.Equal(got, want) {
		for _, n := range got {
			if !slices.Contains(want, n) {
				t.Errorf("bound but not in App.d.ts: %s", n)
			}
		}
		for _, n := range want {
			if !slices.Contains(got, n) {
				t.Errorf("in App.d.ts but not bound: %s", n)
			}
		}
	}
}
