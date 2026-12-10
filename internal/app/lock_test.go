package app

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/lock"
)

// lockAllowed are the bindings with a serverID that work while Davish is
// locked, each with the reason. Everything else that names a server must
// answer APP_LOCKED until the user unlocks.
var lockAllowed = map[string]string{
	// The menu bar and Monitor windows keep their watch while the lock
	// covers them (MonitorSetIdle slows it, alerts keep coming), and a
	// refused Watch would unbalance the count Unwatch takes back. The
	// ticks only carry load figures to Davish's own window.
	"MonitorWatch": "collection keeps running under the lock; paired with MonitorUnwatch",
	// Stopping collection gives nothing away and must not leave a watch
	// running when a window closes.
	"MonitorUnwatch": "only stops collection",
	// Forgetting a sudo password only removes a secret from memory; the
	// lock itself wipes them the same way.
	"SudoForget": "only wipes a secret",
}

// Every binding that names a server reaches that server or its secrets, so
// each one must refuse while Davish is locked (.claude/docs/adr/0007).
func TestEveryServerBindingChecksTheLock(t *testing.T) {
	names := serverBindings(t)
	if len(names) < 100 {
		t.Fatalf("found only %d server bindings; the source scan is broken", len(names))
	}
	for name := range lockAllowed {
		if !slices.Contains(names, name) {
			t.Errorf("lockAllowed lists %s, which is not a server binding", name)
		}
	}
	a := lockedApp(t)
	v := reflect.ValueOf(a)
	for _, name := range names {
		if _, ok := lockAllowed[name]; ok {
			continue
		}
		m := v.MethodByName(name)
		if !m.IsValid() {
			t.Errorf("%s: not a method of *App", name)
			continue
		}
		if err := callLocked(m); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// callLocked calls a binding with "srv" for the server and zero values for
// the rest; it is nil when the binding returned APP_LOCKED.
func callLocked(m reflect.Value) (fail error) {
	mt := m.Type()
	errType := reflect.TypeFor[error]()
	at := -1
	for i := mt.NumOut() - 1; i >= 0; i-- {
		if mt.Out(i) == errType {
			at = i
			break
		}
	}
	if at < 0 {
		return errors.New("returns no error, so it cannot answer APP_LOCKED")
	}
	in := make([]reflect.Value, mt.NumIn())
	for i := range in {
		in[i] = reflect.Zero(mt.In(i))
	}
	in[0] = reflect.ValueOf("srv")
	defer func() {
		if r := recover(); r != nil {
			fail = fmt.Errorf("went past the lock and panicked: %v", r)
		}
	}()
	var out []reflect.Value
	if mt.IsVariadic() {
		out = m.CallSlice(in)
	} else {
		out = m.Call(in)
	}
	err, _ := out[at].Interface().(error)
	if err == nil {
		return errors.New("returned no error, want APP_LOCKED")
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.AppLocked {
		return fmt.Errorf("returned %w, want APP_LOCKED", err)
	}
	return nil
}

// serverBindings are the exported *App methods whose first parameter is
// serverID string, read from this package's source: reflection knows the
// types but not the names.
func serverBindings(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var out []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() || len(fn.Type.Params.List) == 0 {
				continue
			}
			recv, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok || recv.X.(*ast.Ident).Name != "App" {
				continue
			}
			first := fn.Type.Params.List[0]
			typ, ok := first.Type.(*ast.Ident)
			if ok && typ.Name == "string" && first.Names[0].Name == "serverID" {
				out = append(out, fn.Name.Name)
			}
		}
	}
	slices.Sort(out)
	return out
}

// lockedApp is an App with only a lock, and that lock on: a binding that
// checks the lock returns before it touches a service, and one that does
// not reaches a nil service and panics.
func lockedApp(t *testing.T) *App {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	l := lock.New(setLockKeyring{}, noBiometric{}, noEmit{}, log, func() error { return nil }, lock.Options{})
	if err := l.Check(); err == nil {
		t.Fatal("the test lock is not on")
	}
	return &App{ctx: context.Background(), lock: l, log: log}
}

// setLockKeyring has a lock password set and nothing else of note.
type setLockKeyring struct{}

func (setLockKeyring) Set(string, string, string) error   { return nil }
func (setLockKeyring) Get(string, string) (string, error) { return "set", nil }
func (setLockKeyring) Delete(string, string) error        { return nil }

type noBiometric struct{}

func (noBiometric) Available() bool                            { return false }
func (noBiometric) Authenticate(context.Context, string) error { return errors.New("none") }

type noEmit struct{}

func (noEmit) Emit(string, any) {}
