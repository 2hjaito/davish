package profile

import "testing"

func TestSuffix(t *testing.T) {
	cases := []struct {
		env, want string
		ok        bool
	}{
		{"", "davish", true},
		{"b", "davish-b", true},
		{"test-2", "davish-test-2", true},
		{"B", "davish-invalid-profile", false},
		{"../x", "davish-invalid-profile", false},
		{"-b", "davish-invalid-profile", false},
		{"a b", "davish-invalid-profile", false},
		{"abcdefghijklmnopqrstuvwxyz0123456", "davish-invalid-profile", false},
	}
	for _, c := range cases {
		t.Setenv(Env, c.env)
		if got := Suffix("davish"); got != c.want {
			t.Errorf("%q: Suffix = %q, want %q", c.env, got, c.want)
		}
		if err := Check(); (err == nil) != c.ok {
			t.Errorf("%q: Check = %v, want ok=%v", c.env, err, c.ok)
		}
	}
}
