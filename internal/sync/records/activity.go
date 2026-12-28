package records

import (
	"encoding/json"
	"regexp"

	"davish/internal/store"
)

// TypeActivity is a device's own list of the servers it connected to last,
// for the account's device list. There is one per device, its local id is
// the device's id, and only that device writes it. It is sealed like every
// record: davish.app stores it and cannot read it.
const TypeActivity = "activity"

// MaxActivity is how many servers a device lists, the latest ones.
const MaxActivity = 10

// ServerUse is one server a device connected to. The server is named by its
// store id only: each computer shows the name it has for it, and a server it
// does not have is not shown.
type ServerUse struct {
	ID string `json:"id"`
	// Distro is the logo key of the server's system (platform.Distro), ""
	// when unknown. The server's own record leaves it out.
	Distro string `json:"distro,omitempty"`
	// At is when the device last connected, RFC 3339.
	At string `json:"at"`
}

// Activity is the data of an activity record.
type Activity struct {
	Servers []ServerUse `json:"servers"`
}

var distroKey = regexp.MustCompile(`^[a-z0-9-]{0,32}$`)

// FromActivity is the item of device's own list.
func FromActivity(device string, servers []ServerUse, at string) (Item, error) {
	data, err := json.Marshal(Activity{Servers: servers})
	if err != nil {
		return Item{}, err
	}
	return Item{Type: TypeActivity, LocalID: device, Data: data, UpdatedAt: at}, nil
}

func checkActivity(it Item) (Activity, error) {
	var a Activity
	if err := decodeData(it.Data, &a); err != nil {
		return Activity{}, err
	}
	if len(a.Servers) > MaxActivity {
		return Activity{}, ErrInvalid
	}
	seen := map[string]bool{}
	for _, s := range a.Servers {
		if !store.ValidID(s.ID) || seen[s.ID] || !distroKey.MatchString(s.Distro) || !validStamp(s.At) {
			return Activity{}, ErrInvalid
		}
		seen[s.ID] = true
	}
	return a, nil
}
