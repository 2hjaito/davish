package platform

import "testing"

func TestDisplayKnown(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{}, false},
		{map[string]string{"XDG_SESSION_TYPE": "tty"}, false},
		{map[string]string{"DISPLAY": ":0"}, true},
		{map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, true},
	} {
		if got := DisplayKnown(env(c.env)); got != c.want {
			t.Errorf("DisplayKnown(%v) = %v, want %v", c.env, got, c.want)
		}
	}
}
