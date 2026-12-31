package records

import (
	"errors"
	"testing"
)

func TestActivityIsCheckedBeforeUse(t *testing.T) {
	const at, id = "2026-12-28T10:00:00Z", "0123456789abcdef"
	ok := ServerUse{ID: id, Distro: "ubuntu", At: at}
	many := make([]ServerUse, MaxActivity+1)
	for i := range many {
		many[i] = ServerUse{ID: "0123456789abcde" + string("0123456789abcdef"[i]), At: at}
	}
	for name, tc := range map[string]struct {
		uses   []ServerUse
		device string
		want   error
	}{
		"good":                 {[]ServerUse{ok}, "dev-1", nil},
		"unknown system":       {[]ServerUse{{ID: id, At: at}}, "dev-1", nil},
		"another device's":     {[]ServerUse{ok}, "dev-2", ErrInvalid},
		"not a server id":      {[]ServerUse{{ID: "../x", At: at}}, "dev-1", ErrInvalid},
		"markup as the system": {[]ServerUse{{ID: id, Distro: "<b>", At: at}}, "dev-1", ErrInvalid},
		"no time":              {[]ServerUse{{ID: id}}, "dev-1", ErrInvalid},
		"twice":                {[]ServerUse{ok, ok}, "dev-1", ErrInvalid},
		"too many":             {many, "dev-1", ErrInvalid},
	} {
		it, err := FromActivity("dev-1", tc.uses, at)
		if err != nil {
			t.Fatal(err)
		}
		it.DeviceID = tc.device
		if _, err := Check(it); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}
