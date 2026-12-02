//go:build !windows

package puttyimport

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"davish/internal/apperr"
)

// Load reads the sessions PuTTY for Linux and macOS keeps in
// ~/.putty/sessions under home: one file per session, named after it, of
// Key=Value lines. No such folder is no sessions.
func Load(home string) (Sessions, error) {
	return loadDir(filepath.Join(home, ".putty", "sessions"))
}

// maxSessionFile bounds one session file; PuTTY's are a few kilobytes.
const maxSessionFile = 256 << 10

func loadDir(dir string) (Sessions, error) {
	out := Sessions{Sessions: []Session{}, Skipped: []Skipped{}}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, apperr.Wrap(apperr.Internal, "read PuTTY's sessions", err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() > maxSessionFile {
			continue
		}
		settings, err := readSession(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		out.add(decodeName(e.Name()), func(k string) string { return settings[k] })
	}
	return out, nil
}

// readSession reads the Key=Value lines of one session file.
func readSession(path string) (map[string]string, error) {
	f, err := os.Open(path) //nolint:gosec // a file in PuTTY's own sessions folder
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read only
	settings := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			settings[k] = v
		}
	}
	return settings, sc.Err()
}
