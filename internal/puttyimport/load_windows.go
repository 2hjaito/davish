package puttyimport

import (
	"errors"
	"strconv"

	"golang.org/x/sys/windows/registry"

	"davish/internal/apperr"
)

// sessionsKey is where PuTTY for Windows keeps its saved sessions, one
// subkey per session named after it.
const sessionsKey = `Software\SimonTatham\PuTTY\Sessions`

// Load reads PuTTY's sessions from the current user's registry; home is not
// used on Windows. No PuTTY is no sessions.
func Load(_ string) (Sessions, error) {
	return loadKey(registry.CURRENT_USER, sessionsKey)
}

// keys are the only settings read: never ProxyPassword or anything else.
var keys = []string{"Protocol", "HostName", "UserName", "PortNumber", "PublicKeyFile", "ProxyMethod", "PortForwardings"}

func loadKey(root registry.Key, path string) (Sessions, error) {
	out := Sessions{Sessions: []Session{}, Skipped: []Skipped{}}
	k, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS)
	if errors.Is(err, registry.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, apperr.Wrap(apperr.Internal, "read PuTTY's sessions", err)
	}
	defer k.Close() //nolint:errcheck // read only
	names, err := k.ReadSubKeyNames(maxSessions)
	if err != nil && len(names) == 0 {
		return out, apperr.Wrap(apperr.Internal, "list PuTTY's sessions", err)
	}
	for _, name := range names {
		sk, err := registry.OpenKey(k, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		settings := map[string]string{}
		for _, key := range keys {
			if s, _, err := sk.GetStringValue(key); err == nil {
				settings[key] = s
			} else if n, _, err := sk.GetIntegerValue(key); err == nil {
				settings[key] = strconv.FormatUint(n, 10)
			}
		}
		sk.Close() //nolint:errcheck,gosec // read only
		out.add(decodeName(name), func(k string) string { return settings[k] })
	}
	return out, nil
}
