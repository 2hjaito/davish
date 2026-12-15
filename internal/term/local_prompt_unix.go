//go:build !windows

package term

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"davish/internal/profile"
)

//go:embed prompt.zsh
var promptZsh string

// zshStartup are the startup files of the ZDOTDIR Davish points zsh at. Each
// reads the user's own file of the same name from their ZDOTDIR (their home
// by default) with ZDOTDIR set back to it, so frameworks that look at
// ZDOTDIR (history, completion dumps) see the usual place. .zlogin, the last
// one a login shell reads, then loads Davish's prompt and leaves ZDOTDIR as
// the user had it.
var zshStartup = map[string]string{
	".zshenv":   zshLoad(".zshenv", ""),
	".zprofile": zshLoad(".zprofile", ""),
	".zshrc":    zshLoad(".zshrc", ""),
	".zlogin": zshLoad(".zlogin", `
source "$__davish_zdotdir/prompt.zsh"
if [[ $DAVISH_ZDOTDIR == "$HOME" && -z $DAVISH_ZDOTDIR_SET ]]; then
	unset ZDOTDIR
else
	ZDOTDIR=$DAVISH_ZDOTDIR
fi
unset __davish_zdotdir DAVISH_ZDOTDIR DAVISH_ZDOTDIR_SET`),
}

func zshLoad(file, after string) string {
	return fmt.Sprintf(`# Written by Davish for its terminal tab on this computer (ADR 0034).
__davish_zdotdir=${__davish_zdotdir:-$ZDOTDIR}
ZDOTDIR=$DAVISH_ZDOTDIR
[[ -r "$ZDOTDIR/%[1]s" ]] && source "$ZDOTDIR/%[1]s"
DAVISH_ZDOTDIR=$ZDOTDIR
ZDOTDIR=$__davish_zdotdir%[2]s
`, file, after)
}

// withPrompt gives zsh and bash 4+ Davish's prompt, after the user's own
// startup files. Any other shell, or any failure to write the files, leaves
// the shell as it is.
func (s *Service) withPrompt(name string, args, env []string) ([]string, []string) {
	dir, err := promptDir()
	if err != nil {
		s.log.Warn("local prompt files", "err", err)
		return args, env
	}
	switch filepath.Base(name) {
	case "zsh":
		zdot := filepath.Join(dir, "zsh")
		files := map[string]string{"prompt.zsh": promptZsh}
		for f, body := range zshStartup {
			files[f] = body
		}
		if err := writeFiles(zdot, files); err != nil {
			s.log.Warn("local prompt files", "err", err)
			return args, env
		}
		// An empty ZDOTDIR means the home folder, as zsh reads it.
		orig := os.Getenv("ZDOTDIR")
		own := orig != ""
		if !own {
			orig, _ = os.UserHomeDir()
		}
		env = append(env, "ZDOTDIR="+zdot, "DAVISH_ZDOTDIR="+orig)
		if own {
			env = append(env, "DAVISH_ZDOTDIR_SET=1")
		}
		return args, env
	case "bash":
		// prompt.bash keeps to bash 4.2; macOS's /bin/bash is 3.2.
		if bashMajor(name) < 4 {
			return args, env
		}
		rc := filepath.Join(dir, "prompt.bash")
		if err := writeFiles(dir, map[string]string{"prompt.bash": promptScript}); err != nil {
			s.log.Warn("local prompt files", "err", err)
			return args, env
		}
		// The script loads the profiles itself, as a login shell would.
		return []string{"--rcfile", rc, "-i"}, env
	}
	return args, env
}

// promptDir is where the prompt files live: Davish's own cache folder, never
// the user's home.
func promptDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, profile.Suffix("davish"), "shell"), nil
}

// writeFiles writes each file under dir, readable by the user only. They are
// written on every start, so an update of Davish takes effect at once.
func writeFiles(dir string, files map[string]string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// bashMajor is the major version of the bash at path, 0 if it cannot tell.
func bashMajor(path string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "-c", `echo "${BASH_VERSINFO[0]}"`).Output() //nolint:gosec // the user's own shell
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}
