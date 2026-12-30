package term

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"

	"davish/internal/apperr"
)

// LocalShell is a shell on this computer a local tab can open (#712): the
// user's own, the others /etc/shells lists, or on Windows PowerShell,
// Command Prompt, Git Bash and each WSL distribution.
type LocalShell struct {
	// ID names it to StartLocalShell; the frontend never passes a path.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Default marks the shell a local tab opens when none is picked.
	Default bool `json:"default"`
}

// localChoice is a LocalShell with what it runs.
type localChoice struct {
	LocalShell
	path string
	args []string
}

// LocalShells lists the shells on this computer, the default first.
func (s *Service) LocalShells() []LocalShell {
	cs := listShells()
	out := make([]LocalShell, len(cs))
	for i, c := range cs {
		out[i] = c.LocalShell
	}
	return out
}

// StartLocalShell is StartLocal with the shell id picked (from
// LocalShells); "" is the default. The id is looked up again here, so only
// a shell this computer lists can be started.
func (s *Service) StartLocalShell(cols, rows int, prompt bool, id string) (string, error) {
	if id == "" {
		return s.StartLocal(cols, rows, prompt)
	}
	if err := checkSize(cols, rows); err != nil {
		return "", err
	}
	for _, c := range listShells() {
		if c.ID != id {
			continue
		}
		args, env := append([]string(nil), c.args...), localEnv()
		if prompt {
			args, env = s.withPrompt(c.path, args, env)
		}
		return s.openLocal(cols, rows, c.path, args, env)
	}
	return "", apperr.New(apperr.InvalidInput, "that shell is not on this computer")
}

// etcShells reads /etc/shells: one absolute path a line, comments and
// blank lines skipped, nologin and false left out, each path once.
func etcShells(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || !strings.HasPrefix(line, "/") {
			continue
		}
		base := filepath.Base(line)
		if base == "nologin" || base == "false" || seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
	}
	return out
}

var distroName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// wslDistros reads `wsl.exe -l -q`, which writes UTF-16LE with a BOM on
// some builds, one distribution a line; anything that is not a plain name
// is dropped.
func wslDistros(out []byte) []string {
	text := string(out)
	if len(out) >= 2 && len(out)%2 == 0 && (out[1] == 0 || (out[0] == 0xff && out[1] == 0xfe)) {
		u := make([]uint16, 0, len(out)/2)
		for i := 0; i+1 < len(out); i += 2 {
			u = append(u, uint16(out[i])|uint16(out[i+1])<<8)
		}
		text = string(utf16.Decode(u))
	}
	var names []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.Trim(line, "\r\x00\ufeff \t")
		if distroName.MatchString(line) {
			names = append(names, line)
		}
	}
	return names
}
