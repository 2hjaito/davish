package disk

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Overview is where a filesystem's space goes, measured in one pass.
type Overview struct {
	Mount Mount `json:"mount"`
	// Measured is what du counted under the mount.
	Measured int64 `json:"measured"`
	// Dirs are the folders down to overviewDepth below the mount, largest
	// first, without the mount itself.
	Dirs []Entry `json:"dirs"`
	// Files are the largest files, largest first.
	Files []Entry `json:"files"`
	// Unreadable are the folders du could not enter; what they hold is in
	// Unmeasured.
	Unreadable []string `json:"unreadable"`
	// Deleted are files removed while a process still holds them open:
	// df counts them, du cannot see them.
	Deleted []DeletedFile `json:"deleted"`
	// Unmeasured is used space neither du nor Deleted account for.
	Unmeasured int64 `json:"unmeasured"`
	// Root is set when it was measured as root, through sudo -n.
	Root bool `json:"root"`
	// Partial is set when the measurement ran out of time.
	Partial bool `json:"partial"`
	// AskSudo is set when sudo could measure it all once given the
	// session's password: the UI offers to ask, then measures again.
	AskSudo bool `json:"askSudo"`
	// SudoScan is exactly what measuring as root runs, for the prompt.
	SudoScan string `json:"sudoScan,omitempty"`
	// SudoMeasure is a read-only command for the user to run in a terminal
	// with their password, measuring what the user could not read.
	SudoMeasure string `json:"sudoMeasure"`
	// Skipped is set when the mount is not measured at all, and names why
	// as a code the UI turns into a sentence (skippedWindowsDrive). Nothing
	// was measured, so every used byte is in Unmeasured; the UI shows this
	// reason instead of drawing that part as hatching, which would claim
	// the folders were unreadable (#705).
	Skipped string `json:"skipped,omitempty"`
}

// skippedWindowsDrive is the reason Overview gives for a Windows disk that
// WSL attaches to the distribution at /mnt/<letter>: it is a filesystem of
// Windows, served over 9P (or drvfs in WSL 1), not one of the distribution,
// so walking it from inside would be either impossible or hours of 9P reads.
// The numbers df reports are Windows' own and are passed on as they are.
const skippedWindowsDrive = "windows-drive"

// skippedOther is what a mount says when the script refused to measure it
// without naming a reason: the UI still says it was not measured rather than
// drawing an empty disk.
const skippedOther = "other"

// DeletedFile is a deleted file a process keeps open.
type DeletedFile struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	PID     int    `json:"pid"`
	Command string `json:"command"`
}

const (
	// overviewDepth is how deep below the mount folders are listed.
	overviewDepth = 3
	// minDir and minFile keep the lists to what matters.
	minDir  = 1 << 20
	minFile = 50 << 20
	// maxDirs and maxFiles cap the lists.
	maxDirs  = 3000
	maxFiles = 50
	// overviewTimeout bounds each of du and find on the server.
	overviewTimeout = 90 * time.Second
)

// overviewScript measures the mount in $1. Fixed text: the mount is an
// argument, never part of the script. $2 is the list of mounted filesystems
// and defaults to /proc/mounts: a test passes its own, since it cannot change
// the real one. The C locale keeps du's messages in the plain quotes
// duUnreadable reads.
//
// Everything it prints ends with NUL, section names included: a folder or a
// file can be named with a new line, and a name read as two lines forges an
// entry, or a section, with a path and size of its owner's choosing. du's
// messages go to a file of their own and come back as one record.
//
// A Windows disk that WSL attaches at /mnt/<letter> is answered before any
// walking: du over 9P either cannot read the disk or takes hours, and the
// empty answer that arrives used to be drawn as a disk nobody had measured,
// with no reason anywhere (#705). The mount is still reported by df, so the
// used and free numbers stay.
var overviewScript = `export LC_ALL=C; m="$1"; mounted=${2:-/proc/mounts}
ft=$(awk -v m="$m" '$2 == m { print $3; exit }' "$mounted" 2>/dev/null)
case "$ft:$m" in
9p:/mnt/?|drvfs:/mnt/?)
  printf '%s\0' --skip--; printf '%s\0' ` + skippedWindowsDrive +
	`; printf '%s\0' --df--; printf '%s\0' "$(df -kP -- "$m")"; exit 0;;
esac
dev=$(stat -c %d -- "$m"); e=$(mktemp 2>/dev/null) || e=/dev/null
printf '%s\0' --df--; printf '%s\0' "$(df -kP -- "$m")"
printf '%s\0' --du--; timeout ` + strconv.Itoa(int(overviewTimeout/time.Second)) + ` du -x -d ` + strconv.Itoa(overviewDepth) + ` -k -0 -- "$m" 2>"$e"; printf 'exit:%s\0' "$?"
printf '%s\0' --duerr--; printf '%s\0' "$(cat "$e" 2>/dev/null)"; [ "$e" = /dev/null ] || rm -f "$e"
printf '%s\0' --files--; timeout ` + strconv.Itoa(int(overviewTimeout/time.Second)) + ` find "$m" -xdev -type f -size +` + strconv.Itoa(minFile>>20) + `M -printf '%s\t%p\0' 2>/dev/null | sort -z -rn | head -z -n ` + strconv.Itoa(maxFiles) + `
printf '%s\0' --deleted--; find /proc/[0-9]*/fd -lname '*(deleted)' 2>/dev/null | while read -r f; do
  set -- $(stat -L -c '%s %d' -- "$f" 2>/dev/null) || continue
  [ "$2" = "$dev" ] || continue
  p=${f#/proc/}; p=${p%%/*}
  printf '%s\t%s\t%s\t%s\0' "$1" "$p" "$(cat /proc/$p/comm 2>/dev/null)" "$(readlink -- "$f")"
done | sort -z -rn | head -z -n 50; true`

// overviewLine runs overviewScript as root when sudo needs no password,
// as the user otherwise, and says which on the first line.
func overviewLine(mount string) string {
	script := shellx.Quote(overviewScript)
	m := shellx.Quote(mount)
	return `if sudo -n true 2>/dev/null; then printf 'as:root\0'; sudo -n sh -c ` + script + ` sh ` + m +
		`; else printf 'as:user\0'; sh -c ` + script + ` sh ` + m + `; fi`
}

// rootOverviewLine is overviewLine's root branch, for sudo.Keeper, which
// runs it as root itself.
func rootOverviewLine(mount string) string {
	return `printf 'as:root\0'; sh -c ` + shellx.Quote(overviewScript) + ` sh ` + shellx.Quote(mount)
}

// Overview measures the filesystem mounted at mount. token names the scan
// for Cancel.
func (s *Service) Overview(ctx context.Context, serverID, mount, token string) (Overview, error) {
	if !path.IsAbs(mount) || strings.ContainsAny(mount, "\n\r") {
		return Overview{}, apperr.New(apperr.InvalidInput, "mount must be an absolute path")
	}
	mount = path.Clean(mount)
	ctx, cancel := context.WithTimeout(ctx, 3*overviewTimeout)
	defer cancel()
	defer s.track(token, cancel)()
	// As root when sudo needs no password or the session has it, so that
	// root's folders count; as the user otherwise.
	line := rootOverviewLine(mount)
	res, ok, locked, err := s.measureAsRoot(ctx, serverID, line)
	if err != nil {
		return Overview{}, err
	}
	if !ok {
		line = overviewLine(mount)
		if res, err = s.run.RunLine(ctx, serverID, app, line); err != nil {
			return Overview{}, err
		}
	}
	o := parseOverview(res.Stdout, mount)
	// A mount whose measurement counted nothing at all is what the screen
	// showed as a hatched disk with no reason (#705). Write down what the
	// command really answered, with the command itself: on a host reached
	// through wsl.exe that is the only way to see it, and a user can paste
	// the lines instead of describing a picture.
	if s.log != nil && o.Measured == 0 && o.Skipped == "" {
		s.log.Warn("disk overview measured nothing",
			"server", serverID, "mount", mount, "exit", res.Exit, "partial", o.Partial,
			"cmd", line, "stdout", head(res.Stdout), "stderr", head(res.Stderr))
	}
	// A skipped mount is not measured with a password either: offering sudo
	// would promise a scan that never runs (#705).
	o.AskSudo = locked && !o.Root && o.Skipped == ""
	if o.AskSudo {
		o.SudoScan = shellx.Cmd("sudo", "sh", "-c", rootOverviewLine(mount)).String()
	}
	o.SudoMeasure = shellx.Cmd("sudo", "du", "-xh", "-d", "2", "--", mount).String() + ` 2>/dev/null | sort -h | tail -n 25`
	return o, nil
}

// head is the first bytes of what a command printed, quoted so the framing
// stays visible (a NUL shows as \x00, which is what says whether records
// arrived at all) and short enough for one log line.
func head(b []byte) string {
	const n = 400
	if len(b) > n {
		return fmt.Sprintf("%q…", b[:n])
	}
	return fmt.Sprintf("%q", b)
}

// track lets Cancel stop the scan named token until the returned func runs.
func (s *Service) track(token string, cancel context.CancelFunc) func() {
	if token == "" {
		return func() {}
	}
	s.mu.Lock()
	s.scans[token] = cancel
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.scans, token)
		s.mu.Unlock()
	}
}

// overviewMarkers are the records the script prints of its own accord: the
// identity it measured as, and the name of each section that follows.
var overviewMarkers = []string{
	"as:root", "as:user",
	"--df--", "--du--", "--duerr--", "--files--", "--deleted--", "--skip--",
}

// firstMarker finds a marker at the end of rec: whatever a shell printed
// before the script ran (a greeting from a profile, a hint from sudo) has no
// NUL of its own, so it arrives glued to the front of the first marker. A
// record that ends with a marker is that marker; anything else is noise and
// is dropped (#705).
func firstMarker(rec string) (string, bool) {
	for _, m := range overviewMarkers {
		if strings.HasSuffix(rec, m) {
			return m, true
		}
	}
	return "", false
}

func parseOverview(out []byte, mount string) Overview {
	o := Overview{Dirs: []Entry{}, Files: []Entry{}, Unreadable: []string{}, Deleted: []DeletedFile{}}
	cur := ""
	skipped := false
	started := false
	var df []byte
	for _, rec := range records(out) {
		if !started {
			m, ok := firstMarker(rec)
			if !ok {
				continue
			}
			rec, started = m, true
		}
		switch rec {
		case "as:root":
			o.Root = true
			continue
		case "as:user":
			continue
		case "--df--", "--du--", "--duerr--", "--files--", "--deleted--", "--skip--":
			cur = strings.Trim(rec, "-")
			skipped = skipped || cur == "skip"
			continue
		}
		switch cur {
		case "skip":
			o.Skipped = rec
		case "df":
			df = append(append(df, rec...), '\n')
		case "du":
			if code, ok := strings.CutPrefix(rec, "exit:"); ok {
				o.Partial = code == "124"
				continue
			}
			kb, p, ok := strings.Cut(rec, "\t")
			n, err := strconv.ParseInt(kb, 10, 64)
			if !ok || err != nil {
				continue
			}
			if path.Clean(p) == mount {
				o.Measured = n << 10
			} else if n<<10 >= minDir && len(o.Dirs) < maxDirs*4 {
				o.Dirs = append(o.Dirs, Entry{Path: p, Size: n << 10})
			}
		case "duerr":
			// du's own messages, one per line.
			for line := range strings.Lines(rec) {
				if dir, ok := duUnreadable(strings.TrimRight(line, "\r\n")); ok {
					o.Unreadable = append(o.Unreadable, dir)
				}
			}
		case "files":
			n, p, ok := strings.Cut(rec, "\t")
			b, err := strconv.ParseInt(n, 10, 64)
			if ok && err == nil {
				o.Files = append(o.Files, Entry{Path: p, Size: b})
			}
		case "deleted":
			f := strings.SplitN(rec, "\t", 4)
			if len(f) != 4 {
				continue
			}
			b, err1 := strconv.ParseInt(f[0], 10, 64)
			pid, err2 := strconv.Atoi(f[1])
			if err1 != nil || err2 != nil {
				continue
			}
			o.Deleted = append(o.Deleted, DeletedFile{Size: b, PID: pid, Command: f[2], Path: strings.TrimSuffix(f[3], " (deleted)")})
		}
	}
	if ms := parseDF(df); len(ms) > 0 {
		o.Mount = ms[0]
	}
	// A mount the script refused to walk still says so: a UI with a reason
	// code it does not know names the refusal instead of drawing nothing.
	if skipped && o.Skipped == "" {
		o.Skipped = skippedOther
	}
	bySize := func(a, b Entry) int {
		if c := cmp.Compare(b.Size, a.Size); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	}
	slices.SortFunc(o.Dirs, bySize)
	o.Dirs = o.Dirs[:min(len(o.Dirs), maxDirs)]
	slices.SortFunc(o.Files, bySize)
	var held int64
	for _, d := range o.Deleted {
		held += d.Size
	}
	// Everything used that du did not count is unmeasured. A mount the
	// script refused to walk is all unmeasured, and Skipped says why: the UI
	// shows that reason instead of hatching the whole disk (#705).
	o.Unmeasured = max(0, o.Mount.Used-o.Measured-held)
	return o
}

// duUnreadable reads du's "cannot read directory '/x': Permission denied"
// (or "cannot open"), as GNU du prints them.
func duUnreadable(line string) (string, bool) {
	rest, ok := strings.CutPrefix(line, "du: cannot ")
	if !ok {
		return "", false
	}
	_, rest, ok = strings.Cut(rest, " '")
	if !ok {
		return "", false
	}
	dir, _, ok := strings.Cut(rest, "': ")
	return dir, ok
}
