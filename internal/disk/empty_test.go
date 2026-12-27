package disk

import "testing"

// A scan that timed out prints no records at all. Entries must still be an
// empty list: a nil slice marshals to null, and the frontend iterating it
// threw and took the whole Disk pane down (#679).
func TestParseDUNeverReturnsNilEntries(t *testing.T) {
	for _, out := range []string{"", "exit:124\x00--duerr--\x00\x00", "--duerr--\x00"} {
		u := parseDU([]byte(out), "/var/lib/containerd")
		if u.Entries == nil {
			t.Fatalf("%q: entries is nil", out)
		}
		if u.Unreadable == nil {
			t.Fatalf("%q: unreadable is nil", out)
		}
	}
}
