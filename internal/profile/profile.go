// Package profile lets a second copy of Davish run beside the first on one
// computer, for testing sync between two "computers" (DAVISH_PROFILE). A
// profile has its own config folder, log folder and keychain entries, so
// neither copy reads or overwrites what the other keeps. With the variable
// unset nothing changes: the folders and the keychain service are the ones
// Davish has always used.
package profile

import (
	"fmt"
	"os"
	"regexp"
)

// Env names the profile. It is meant for development and testing.
const Env = "DAVISH_PROFILE"

var valid = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Name is the profile from DAVISH_PROFILE, or "" for the default one.
func Name() string { return os.Getenv(Env) }

// Check reports a profile name that cannot be used. main stops on it, so a
// typo never falls back to the default profile's data.
func Check() error {
	n := Name()
	if n == "" || valid.MatchString(n) {
		return nil
	}
	return fmt.Errorf("%s=%q: use 1 to 32 lowercase letters, digits or dashes, starting with a letter or digit", Env, n)
}

// Suffix returns base for the default profile and base-name for another,
// for a folder or a keychain service. A name Check refuses still gets a
// name of its own, never base, should Suffix run before Check does.
func Suffix(base string) string {
	n := Name()
	switch {
	case n == "":
		return base
	case !valid.MatchString(n):
		return base + "-invalid-profile"
	}
	return base + "-" + n
}
