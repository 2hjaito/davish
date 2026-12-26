package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"

	"davish/internal/apperr"
)

type target struct{ calls int }

type Pair struct {
	A string `json:"a"`
	B int    `json:"b"`
}

func (t *target) Nothing()                        { t.calls++ }
func (t *target) Add(a, b int) int                { return a + b }
func (t *target) Swap(p Pair) (Pair, error)       { return Pair{A: fmt.Sprint(p.B), B: len(p.A)}, nil }
func (t *target) Fail() error                     { return apperr.New(apperr.ConnNotConnected, "gone") }
func (t *target) FailPlain() (string, error)      { return "", errors.New("disk on fire") }
func (t *target) OK() error                       { return nil }
func (t *target) Boom() int                       { panic("boom") }
func (t *target) Many() (int, int, error)         { return 1, 2, nil }
func (t *target) Variadic(xs ...int) int          { return len(xs) }
func (t *target) NotError() (int, int)            { return 1, 2 }
func (t *target) Lifecycle()                      {}
func (t *target) Nil() []string                   { return nil }
func (t *target) Ptr(p *Pair) string              { return p.A }
func (t *target) unexported() int                 { return 1 } //nolint:unused // must not be bound
func (t *target) Slice(ids []uint64) (int, error) { return len(ids), nil }

// format is the desktop's ErrorFormatter in short: JSON text.
func format(err error) any {
	b, _ := json.Marshal(apperr.Format(err))
	return string(b)
}

func newD() (*Dispatcher, *target) {
	t := &target{}
	return New(t, format, "Lifecycle"), t
}

func code(t *testing.T, err error) apperr.Code {
	t.Helper()
	e, ok := errors.AsType[*Error](err)
	if !ok {
		t.Fatalf("err = %v, want *bridge.Error", err)
	}
	var p apperr.Error
	if jErr := json.Unmarshal([]byte(e.Payload), &p); jErr != nil {
		t.Fatalf("payload %q: %v", e.Payload, jErr)
	}
	return p.Code
}

func TestMethodsAreWhatWailsBinds(t *testing.T) {
	d, _ := newD()
	want := []string{"Add", "Boom", "Fail", "FailPlain", "Nil", "Nothing", "OK", "Ptr", "Slice", "Swap"}
	if got := d.Methods(); !slices.Equal(got, want) {
		t.Fatalf("methods = %v, want %v", got, want)
	}
}

func TestCallResults(t *testing.T) {
	d, tg := newD()
	cases := []struct{ method, args, want string }{
		{"Nothing", `[]`, `null`},
		{"Nothing", ``, `null`},
		{"Add", `[2,3]`, `5`},
		{"Swap", `[{"a":"xyz","b":7}]`, `{"a":"7","b":3}`},
		{"OK", `[]`, `null`},
		{"Nil", `[]`, `null`},
		{"Ptr", `[{"a":"p"}]`, `"p"`},
		{"Slice", `[[1,2,3]]`, `3`},
	}
	for _, c := range cases {
		got, err := d.Call(c.method, []byte(c.args))
		if err != nil || string(got) != c.want {
			t.Errorf("%s(%s) = %s, %v; want %s", c.method, c.args, got, err, c.want)
		}
	}
	if tg.calls != 2 {
		t.Errorf("Nothing ran %d times, want 2", tg.calls)
	}
}

func TestCallErrors(t *testing.T) {
	d, _ := newD()
	cases := []struct {
		method, args string
		want         apperr.Code
	}{
		{"Missing", `[]`, apperr.InvalidInput},
		{"unexported", `[]`, apperr.InvalidInput},
		{"Lifecycle", `[]`, apperr.InvalidInput},
		{"Many", `[]`, apperr.InvalidInput},
		{"Add", `[1]`, apperr.InvalidInput},
		{"Add", `[1,2,3]`, apperr.InvalidInput},
		{"Add", `["1",2]`, apperr.InvalidInput},
		{"Add", `{"a":1}`, apperr.InvalidInput},
		{"Fail", `[]`, apperr.ConnNotConnected},
		{"FailPlain", `[]`, apperr.Internal},
		{"Boom", `[]`, apperr.Internal},
	}
	for _, c := range cases {
		got, err := d.Call(c.method, []byte(c.args))
		if got != nil {
			t.Errorf("%s(%s) result = %s, want none", c.method, c.args, got)
		}
		if err == nil {
			t.Errorf("%s(%s): no error", c.method, c.args)
			continue
		}
		if g := code(t, err); g != c.want {
			t.Errorf("%s(%s) code = %s, want %s", c.method, c.args, g, c.want)
		}
	}
}

// A formatter that returns an object, not text, still gives JSON.
func TestObjectFormatter(t *testing.T) {
	d := New(&target{}, func(err error) any { return apperr.Format(err) })
	_, err := d.Call("Fail", nil)
	if code(t, err) != apperr.ConnNotConnected {
		t.Fatal(err)
	}
}
