// Package disk finds what fills a server's disk: the size of one folder's
// children at a time, and cleanups with the space they would free.
package disk

import (
	"bufio"
	"bytes"
	"context"
	"log/slog"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// app is the name commands are recorded under in the audit log.
const app = "disk"

// Runner runs a command on a server and records it in the audit log.
type Runner interface {
	RunLine(ctx context.Context, serverID, app, line string) (audit.Result, error)
}

// Service measures folders and cleans up.
type Service struct {
	run   Runner
	files Remover
	root  Root
	// log, when set, gets a measurement that counted nothing, with the first
	// bytes of what the command answered: on a host Davish reaches through
	// something else (wsl.exe), that is the only way to see what came back
	// without a screen in front of the user.
	log *slog.Logger

	mu sync.Mutex
	// scans holds the cancel of each running measurement, by the token
	// the frontend chose, so its Cancel button can stop it.
	scans map[string]context.CancelFunc
}

// New creates the service; files deletes what the user picks.
func New(run Runner, files Remover) *Service {
	return &Service{run: run, files: files, scans: map[string]context.CancelFunc{}}
}

// LogTo sends the diagnostics of a measurement that counted nothing to l.
func (s *Service) LogTo(l *slog.Logger) { s.log = l }

// Mount is one mounted filesystem.
type Mount struct {
	Path  string `json:"path"`
	Total int64  `json:"total"` // bytes
	Used  int64  `json:"used"`
}

// mountsLine lists real filesystems in POSIX format (1024-byte blocks).
const mountsLine = `df -kP -x tmpfs -x devtmpfs -x overlay -x squashfs -x efivarfs 2>/dev/null; true`

// Mounts lists the server's filesystems.
func (s *Service) Mounts(ctx context.Context, serverID string) ([]Mount, error) {
	res, err := s.run.RunLine(ctx, serverID, app, mountsLine)
	if err != nil {
		return nil, err
	}
	return parseDF(res.Stdout), nil
}

func parseDF(out []byte) []Mount {
	var ms []Mount
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 6 || f[0] == "Filesystem" {
			continue
		}
		total, err1 := strconv.ParseInt(f[1], 10, 64)
		used, err2 := strconv.ParseInt(f[2], 10, 64)
		if err1 != nil || err2 != nil || total == 0 {
			continue
		}
		ms = append(ms, Mount{Path: strings.Join(f[5:], " "), Total: total << 10, Used: used << 10})
	}
	return ms
}

// Entry is one child of a measured folder.
type Entry struct {
	Path string `json:"path"`
	Size int64  `json:"size"` // bytes
}

// Usage is a measured folder.
type Usage struct {
	Dir     string  `json:"dir"`
	Size    int64   `json:"size"`
	Entries []Entry `json:"entries"`
	// Partial is set when du ran out of time; sizes are what it got to.
	Partial bool `json:"partial"`
	// Root is set when it was measured as root, so a hatched folder inside it
	// is one even root could not enter.
	Root bool `json:"root,omitempty"`
	// Unreadable are the folders du could not enter. Never nil: the map
	// draws them hatched, and an empty rectangle would say "empty" about a
	// folder that only needs root (#679).
	Unreadable []string `json:"unreadable"`
}

// scanTimeout bounds one measurement on the server.
const scanTimeout = 30 * time.Second

// usageScript measures dir's direct children on its own filesystem. Fixed
// text: the folder is an argument, never part of the script. The C locale
// keeps du's messages in the plain quotes duUnreadable reads, and they come
// back in a section of their own so a folder that needs root is named
// instead of silently drawn empty.
//
// Records end with NUL (du -0), not a new line: a folder can be named with a
// new line, and a name read as two lines forges an entry with a size and a
// path of the folder's owner's choosing.
var usageScript = `export LC_ALL=C; d="$1"; e=$(mktemp 2>/dev/null) || e=/dev/null
timeout ` + strconv.Itoa(int(scanTimeout/time.Second)) + ` du -x -d 1 -k -0 -- "$d" 2>"$e"; printf 'exit:%s\0' "$?"
printf '%s\0' --duerr--; printf '%s\0' "$(cat "$e" 2>/dev/null)"; [ "$e" = /dev/null ] || rm -f "$e"`

// usageLine runs usageScript for dir.
func usageLine(dir string) string {
	return "sh -c " + shellx.Quote(usageScript) + " sh " + shellx.Quote(dir)
}

// records splits what a script printed into NUL-ended records. A stream cut
// short — the process was killed, the pipe broke — ends in a record without
// its NUL: it is dropped, since half a line would name a folder that does
// not exist, and the whole records before it are still good.
func records(out []byte) []string {
	i := bytes.LastIndexByte(out, 0)
	if i < 0 {
		return nil
	}
	return strings.Split(string(out[:i]), "\x00")
}

// Usage measures dir's children. token names the scan for Cancel.
func (s *Service) Usage(ctx context.Context, serverID, dir, token string) (Usage, error) {
	if !path.IsAbs(dir) || strings.ContainsAny(dir, "\n\r") {
		return Usage{}, apperr.New(apperr.InvalidInput, "folder must be an absolute path")
	}
	dir = path.Clean(dir)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer s.track(token, cancel)()
	// As root when sudo needs no password or the session already has it, the
	// same way the overview measures: otherwise every folder under /root or a
	// Docker directory comes back hatched for a user who has just unlocked
	// sudo and expects to see inside it (#679).
	if res, ok, _, rerr := s.measureAsRoot(ctx, serverID, rootUsageLine(dir)); rerr != nil {
		return Usage{}, rerr
	} else if ok {
		u := parseDU(res.Stdout, dir)
		u.Root = true
		return u, nil
	}
	res, err := s.run.RunLine(ctx, serverID, app, usageLine(dir))
	if err != nil {
		return Usage{}, err
	}
	return parseDU(res.Stdout, dir), nil
}

// Cancel stops a running Usage; the server's du ends with its session.
func (s *Service) Cancel(token string) {
	s.mu.Lock()
	cancel := s.scans[token]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func parseDU(out []byte, dir string) Usage {
	// Never nil: the frontend iterates entries, and `null` there is a crash
	// that kills the whole pane instead of showing an empty folder (#679).
	u := Usage{Dir: dir, Entries: []Entry{}, Unreadable: []string{}}
	errs := false
	for _, rec := range records(out) {
		if code, ok := strings.CutPrefix(rec, "exit:"); ok {
			u.Partial = code == "124"
			continue
		}
		if rec == "--duerr--" {
			errs = true
			continue
		}
		if errs {
			// du's messages, on their own record.
			for _, line := range strings.Split(rec, "\n") {
				if d, ok := duUnreadable(strings.TrimRight(line, "\r")); ok {
					u.Unreadable = append(u.Unreadable, d)
				}
			}
			errs = false
			continue
		}
		kb, p, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(kb, 10, 64)
		if err != nil {
			continue
		}
		if path.Clean(p) == dir {
			u.Size = n << 10
			continue
		}
		u.Entries = append(u.Entries, Entry{Path: p, Size: n << 10})
	}
	slices.SortFunc(u.Entries, func(a, b Entry) int {
		switch {
		case a.Size > b.Size:
			return -1
		case a.Size < b.Size:
			return 1
		}
		return strings.Compare(a.Path, b.Path)
	})
	return u
}
