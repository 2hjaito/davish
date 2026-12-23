package store

import (
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"

	"davish/internal/profile"
)

// PortableFolder is the folder that, placed next to the Davish executable,
// holds Davish's data instead of the user's config folder (#562, ADR 0047).
// Nobody gets it by accident: the person creates it, and the release archives
// do not carry one.
const PortableFolder = "davish-data"

// Location is where Davish keeps its data.
type Location struct {
	// Dir holds servers.json, settings.json, known_hosts and the rest.
	Dir string `json:"dir"`
	// Portable is true when Dir is the folder next to the executable.
	Portable bool `json:"portable"`
}

// Locate finds the data folder: PortableFolder (or PortableFolder-<profile>
// under DAVISH_PROFILE) next to the executable on Windows and Linux when it
// is a folder, otherwise LocalDir.
func Locate() (Location, error) {
	return locate(goruntime.GOOS, os.Executable, LocalDir)
}

func locate(goos string, executable func() (string, error), local func() (string, error)) (Location, error) {
	if dir, ok := portableDir(goos, executable); ok {
		return Location{Dir: dir, Portable: true}, nil
	}
	dir, err := local()
	if err != nil {
		return Location{}, err
	}
	return Location{Dir: dir}, nil
}

// portableDir is the portable folder next to the executable, when there is
// one. macOS is left out: Gatekeeper may run an app from a randomized copy
// (App Translocation), where no folder sits next to it.
func portableDir(goos string, executable func() (string, error)) (string, bool) {
	if goos != "windows" && goos != "linux" {
		return "", false
	}
	exe, err := executable()
	if err != nil {
		return "", false
	}
	// A link to the binary (~/bin/davish) counts from where the binary is.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := filepath.Join(filepath.Dir(exe), profile.Suffix(PortableFolder))
	// Stat, not Lstat: the folder may itself be a link to a synced folder.
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", false
	}
	return dir, true
}

// DefaultDir is the data folder Locate finds.
func DefaultDir() (string, error) {
	loc, err := Locate()
	return loc.Dir, err
}

// LocalDir is os.UserConfigDir()/davish, or davish-<profile> under
// DAVISH_PROFILE (internal/profile): the data folder when Davish is not
// portable, and always the home of what belongs to this computer alone, such
// as the marker of a lock whose password is in this computer's keychain.
func LocalDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config dir: %w", err)
	}
	return filepath.Join(base, profile.Suffix("davish")), nil
}
