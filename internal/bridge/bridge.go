// Package bridge calls an object's exported methods by name with JSON
// arguments and a JSON result, the way Wails binds them for the desktop
// webview. The phone's core (cmd/mobilecore, ADR 0050) uses it so the phone
// calls the very bindings the desktop frontend calls, without a second
// list of them.
package bridge

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"davish/internal/apperr"
)

// Error is a failed call. Its text is the formatted error as JSON, the
// same {code,message} text the desktop frontend reads from Wails.
type Error struct{ Payload string }

func (e *Error) Error() string { return e.Payload }

// Dispatcher holds the methods of one bound object.
type Dispatcher struct {
	methods map[string]reflect.Value
	format  func(error) any
}

var errType = reflect.TypeFor[error]()

// New binds every exported method of target except those named in skip
// (such as the lifecycle methods Wails does not bind either). format turns
// an error into what the frontend reads, as the desktop's ErrorFormatter.
func New(target any, format func(error) any, skip ...string) *Dispatcher {
	v := reflect.ValueOf(target)
	t := v.Type()
	d := &Dispatcher{methods: map[string]reflect.Value{}, format: format}
	for i := range t.NumMethod() {
		m := t.Method(i)
		if !m.IsExported() || slices.Contains(skip, m.Name) || !bindable(m.Type) {
			continue
		}
		d.methods[m.Name] = v.Method(i)
	}
	return d
}

// bindable is what Wails binds: no variadic arguments, and at most two
// results of which a second one is an error.
func bindable(t reflect.Type) bool {
	if t.IsVariadic() {
		return false
	}
	switch t.NumOut() {
	case 0, 1:
		return true
	case 2:
		return t.Out(1) == errType
	}
	return false
}

// Methods lists the bound names, for tests.
func (d *Dispatcher) Methods() []string {
	names := make([]string, 0, len(d.methods))
	for n := range d.methods {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// Call runs method with args, a JSON array of its parameters, and returns
// its result as JSON (null when it has none). A failed call returns *Error.
func (d *Dispatcher) Call(method string, args []byte) (result []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			result, err = nil, d.fail(fmt.Errorf("binding %s panicked: %v", method, r))
		}
	}()
	fn, ok := d.methods[method]
	if !ok {
		return nil, d.fail(apperr.New(apperr.InvalidInput, "unknown method"))
	}
	in, err := decode(fn.Type(), args)
	if err != nil {
		return nil, d.fail(apperr.Wrap(apperr.InvalidInput, "bad arguments for "+method, err))
	}
	out := fn.Call(in)
	var value any
	switch len(out) {
	case 1:
		if fn.Type().Out(0) == errType {
			if e := asError(out[0]); e != nil {
				return nil, d.fail(e)
			}
		} else {
			value = out[0].Interface()
		}
	case 2:
		if e := asError(out[1]); e != nil {
			return nil, d.fail(e)
		}
		value = out[0].Interface()
	}
	b, err := json.Marshal(value)
	if err != nil {
		return nil, d.fail(fmt.Errorf("encode result of %s: %w", method, err))
	}
	return b, nil
}

func asError(v reflect.Value) error {
	if v.IsNil() {
		return nil
	}
	return v.Interface().(error) //nolint:forcetypeassert // the type is error
}

// decode reads the JSON array args into the parameters of fn.
func decode(fn reflect.Type, args []byte) ([]reflect.Value, error) {
	var raw []json.RawMessage
	if len(args) > 0 {
		if err := json.Unmarshal(args, &raw); err != nil {
			return nil, fmt.Errorf("arguments are not a JSON array: %w", err)
		}
	}
	if len(raw) != fn.NumIn() {
		return nil, fmt.Errorf("got %d arguments, want %d", len(raw), fn.NumIn())
	}
	in := make([]reflect.Value, len(raw))
	for i, r := range raw {
		p := reflect.New(fn.In(i))
		if err := json.Unmarshal(r, p.Interface()); err != nil {
			return nil, fmt.Errorf("argument %d: %w", i+1, err)
		}
		in[i] = p.Elem()
	}
	return in, nil
}

func (d *Dispatcher) fail(err error) error {
	f := d.format(err)
	// The desktop formatter already returns the JSON text.
	if s, ok := f.(string); ok {
		return &Error{Payload: s}
	}
	b, mErr := json.Marshal(f)
	if mErr != nil {
		return &Error{Payload: `{"code":"INTERNAL","message":"internal error"}`}
	}
	return &Error{Payload: string(b)}
}
