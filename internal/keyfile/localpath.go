package keyfile

import (
	"os"
	"runtime"
	"strings"
)

// IsLocalPath tells whether opening path stays on this computer, so a key
// path may be looked at at all. On Windows, opening a path that names
// another machine sends the user's login hash to it; there only a path on
// a drive letter is local (localOnWindows). Elsewhere a path starting with
// two slashes of either kind is refused as well: it is written as a share.
func IsLocalPath(path string) bool {
	if runtime.GOOS == "windows" {
		return localOnWindows(path, workingDir)
	}
	return !strings.HasPrefix(strings.ReplaceAll(path, `\`, "/"), "//")
}

func workingDir() string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return wd
}

// localOnWindows tells whether Windows opens path on a drive of this
// computer: C:\…, C:… or the device forms \\?\C:\… and \\.\C:\…. Every
// other volume is refused: a share (\\host\share, \\?\UNC\…), an NT path
// (\??\…), a device, a volume GUID. A path without a volume (key, \key) is
// relative to the working folder wd returns, and is local when that is. It
// takes no system calls, so it is tested on every system.
func localOnWindows(path string, wd func() string) bool {
	p := strings.ReplaceAll(path, "/", `\`)
	switch {
	case driveLetter(p):
		return true
	case len(p) >= 2 && p[1] == ':':
		return false // a volume that is not a drive letter
	case strings.HasPrefix(p, `\\?\`), strings.HasPrefix(p, `\\.\`):
		rest := p[len(`\\?\`):]
		// Windows evaluates ".." in a \\.\ path past the drive:
		// \\.\C:\..\UNC\host\share is a share.
		return driveLetter(rest) && (len(rest) == 2 || rest[2] == '\\') && !strings.Contains(rest, "..")
	case strings.HasPrefix(p, `\\`), strings.HasPrefix(p, `\?`):
		return false
	default:
		w := wd()
		return w != "" && localOnWindows(w, func() string { return "" })
	}
}

// driveLetter tells a path that starts with a drive: C: or c:.
func driveLetter(p string) bool {
	return len(p) >= 2 && p[1] == ':' && (p[0] >= 'A' && p[0] <= 'Z' || p[0] >= 'a' && p[0] <= 'z')
}
