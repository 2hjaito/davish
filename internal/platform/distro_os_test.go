package platform

import "testing"

// A system with no os-release gets its logo key from the OS: FreeBSD used to
// fall through and keep the generic server glyph (#679).
func TestDistroForOS(t *testing.T) {
	tests := map[OS]string{
		Windows: DistroWindows,
		Darwin:  DistroMacOS,
		FreeBSD: DistroFreeBSD,
		Linux:   "",
		Unknown: "",
	}
	for os, want := range tests {
		if got := DistroForOS(os); got != want {
			t.Errorf("DistroForOS(%s) = %q; want %q", os, got, want)
		}
	}
}
