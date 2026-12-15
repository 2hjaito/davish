// Package sync is the client side of end-to-end encrypted sync with
// davish-api (docs/sync-spec.md, ADR 0043). Nothing in it runs unless sync is
// turned on, and until the beta only DAVISH_SYNC_BETA=1 turns it on (spec 8.6),
// so a person who never signs in pays nothing for it.
package sync

import (
	"os"

	"davish/internal/sync/api"
)

// DefaultSyncURL is the API sync talks to. A build may point elsewhere with
// -ldflags "-X davish/internal/sync.DefaultSyncURL=https://…".
var DefaultSyncURL = "https://api.davish.app"

// NoAccount set to "1" at build time takes every davish.app account feature
// out of the build, for an organisation or a distribution that wants none:
// -ldflags "-X davish/internal/sync.NoAccount=1". DAVISH_NO_ACCOUNT=1 does
// the same at run time.
var NoAccount = ""

const (
	// EnvURL overrides the API at run time, for a davish-api in Docker.
	EnvURL = "DAVISH_SYNC_URL"
	// EnvBeta turns sync on before the beta switch exists in Settings.
	EnvBeta = "DAVISH_SYNC_BETA"
	// EnvNoAccount takes the account features out at run time.
	EnvNoAccount = "DAVISH_NO_ACCOUNT"
)

// URL returns the API base: DAVISH_SYNC_URL when set, else DefaultSyncURL. It
// must be https, or plain http on the loopback for a local davish-api.
func URL() (string, error) {
	return resolveURL(os.Getenv(EnvURL))
}

func resolveURL(env string) (string, error) {
	raw := DefaultSyncURL
	if env != "" {
		raw = env
	}
	u, err := api.CheckBaseURL(raw)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// BetaEnabled reports whether sync may run at all. Only the exact value "1"
// counts, so a stray or empty variable never turns it on, and the account
// features being taken out (AccountsRemoved) wins over it.
func BetaEnabled() bool {
	return os.Getenv(EnvBeta) == "1" && !AccountsRemoved()
}

// AccountsRemoved reports that this build or this run has no davish.app
// account features at all: NoAccount at build time or DAVISH_NO_ACCOUNT=1.
// Then Settings shows no Account card and no switch, and nothing of sync
// runs.
func AccountsRemoved() bool {
	return NoAccount == "1" || os.Getenv(EnvNoAccount) == "1"
}
