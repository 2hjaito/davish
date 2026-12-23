package fs

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// sizesTimeout bounds du on the server.
const sizesTimeout = 30 * time.Second

// FolderSize is what one subfolder holds, in bytes of file content.
type FolderSize struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	// AtLeast is set when something inside was not counted: it could not be
	// read, or is on another disk.
	AtLeast bool `json:"atLeast"`
}

// FolderSizes is what the subfolders of one folder hold. The lists are
// never nil.
type FolderSizes struct {
	Folders []FolderSize `json:"folders"`
	// Locked are the folders that could not be opened; they are not in
	// Folders. It holds the measured folder itself when that was refused.
	Locked []string `json:"locked"`
	// Partial is set when time ran out: a folder in neither list was not
	// reached. Otherwise it is on another disk or btrfs subvolume.
	Partial bool `json:"partial"`
}

// FolderSizes measures the direct subfolders of dir as the login user.
// token names the measurement for CancelSearch. It only reads.
func (s *Service) FolderSizes(ctx context.Context, serverID, dir, token string) (FolderSizes, error) {
	if err := CheckPath(dir); err != nil {
		return FolderSizes{}, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer s.trackSearch(token, cancel)()
	res, err := s.run.RunLine(ctx, serverID, "files", sizesLine(dir))
	if err != nil {
		return FolderSizes{}, err
	}
	return parseSizes(dir, res)
}

// sizesScript measures the subfolders of the folder in $1. Fixed text: the
// folder is an argument, never part of it. It prints, each ended by a NUL: the
// folder's real path, the type of its filesystem, the server's mounts, du's
// rows, the btrfs subvolumes inside, and "end".
//
// du stays on the folder's own filesystem (-x) and adds up what the Size
// column shows for files: -b counts content, not disk blocks, and -l counts a
// hard-linked file in every folder that has it, or all backups but the first
// would look empty. -D follows the folder itself when it is a link. Rows end
// with a new line, not with -0: Ubuntu 26.04's du hands over what it has
// finished only at a new line, and would lose it all when time runs out.
//
// du says nothing about what -x made it skip. The mounts tell, except for
// btrfs subvolumes, which are no mounts; their top folder is always inode 256.
//
// The C locale keeps du's messages in the words readDoubts knows.
const sizesScript = `export LC_ALL=C; t=$(stat -f -c %T -- "$1" 2>/dev/null); ` +
	`printf '%s\0' "$(readlink -f -- "$1")" "$t" "$(cat /proc/self/mountinfo)"; ` +
	`du -b -l -D -x -d 1 -- "$1"; s=$?; printf '\0'; ` +
	`[ "$t" = btrfs ] && find -H "$1" -xdev -mindepth 2 -type d -inum 256 -print0 2>/dev/null; ` +
	`printf 'end\0'; exit $s`

// sizesLine runs sizesScript on dir, for sizesTimeout at most.
//
// Closing the SSH session does not end du: it would read on until its
// timeout, one more for each folder passed through. So a loop beside it
// writes a NUL to stderr every second. That fails once nobody listens; the
// loop then ends the script, and itself. Not to stdout: Ubuntu 26.04's du
// writes a row in pieces, and the NUL could land in the middle.
func sizesLine(dir string) string {
	run := shellx.Cmd("timeout", strconv.Itoa(int(sizesTimeout/time.Second)), "sh", "-c", sizesScript, "sh", dir).String()
	return run + ` & p=$!; ` +
		`(trap '' PIPE; while sleep 1 >/dev/null 2>&1 && kill -0 $p 2>/dev/null; do printf '\0' >&2 2>/dev/null || { kill $p; exit; }; done) & w=$!; ` +
		`wait $p; s=$?; kill $w 2>/dev/null; exit $s`
}

// parseSizes reads what sizesLine printed. du gives a folder it could not
// open the size of its bare entry, and leaves out other disks without a word,
// so its messages and the mounts decide which sizes hold.
func parseSizes(dir string, res audit.Result) (FolderSizes, error) {
	out := FolderSizes{Folders: []FolderSize{}, Locked: []string{}}
	parts := strings.Split(string(res.Stdout), "\x00")
	for len(parts) < 4 {
		parts = append(parts, "")
	}
	realDir, fstype, mounts, after := parts[0], parts[1], parts[2], parts[4:]
	rows := duRows(dir, parts[3])
	known := map[string]bool{}
	for _, r := range rows {
		known[r.Path] = true
	}
	d := readDoubts(dir, strings.ReplaceAll(string(res.Stderr), "\x00", ""), known)

	points, ok := mountPoints(mounts)
	if !ok {
		d.all = true
	}
	for _, p := range points {
		d.skipped(realDir, p, dir)
	}
	complete := len(after) > 0 && slices.Contains(after, "end")
	for _, p := range after {
		d.skipped(dir, p, dir)
	}
	if fstype == "btrfs" && !complete {
		d.all = true
	}

	for _, r := range rows {
		if r.Path != dir && !d.locked[r.Path] {
			r.AtLeast = d.all || d.atLeast[r.Path]
			out.Folders = append(out.Folders, r)
		}
	}
	for p := range d.locked {
		out.Locked = append(out.Locked, p)
	}
	slices.Sort(out.Locked)
	// du names dir last. Without it time ran out, or dir could not be
	// reached, or du did not run: its options are GNU's.
	if !known[dir] {
		out.Partial = res.Exit == 124
		if !out.Partial && !d.locked[dir] {
			return FolderSizes{}, apperr.New(apperr.CmdFailed, firstLine(res.Stderr))
		}
	}
	return out, nil
}

// duRows reads du's rows for dir and its direct subfolders. A new line in a
// name does not start a row: one starts with a size and dir's own path, and
// no name can hold the "/" of that. A row cut off by the timeout is dropped.
func duRows(dir, s string) []FolderSize {
	var rows []FolderSize
	s = s[:strings.LastIndexByte(s, '\n')+1]
	for s != "" {
		size, rest, ok := rowStart(dir, s)
		if !ok {
			return rows
		}
		end := len(dir)
		for {
			i := strings.IndexByte(rest[end:], '\n')
			if i < 0 {
				return rows
			}
			end += i
			if _, _, next := rowStart(dir, rest[end+1:]); next || rest[end+1:] == "" {
				break
			}
			end++
		}
		rows = append(rows, FolderSize{Path: rest[:end], Size: size})
		s = rest[end+1:]
	}
	return rows
}

// rowStart reads "<size>\t" when dir's path, or one below it, follows. rest
// starts with that path.
func rowStart(dir, s string) (size int64, rest string, ok bool) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == len(s) || s[i] != '\t' {
		return 0, "", false
	}
	size, err := strconv.ParseInt(s[:i], 10, 64)
	rest = s[i+1:]
	if err != nil || !strings.HasPrefix(rest, below(dir)) && !strings.HasPrefix(rest, dir+"\n") {
		return 0, "", false
	}
	return size, rest, true
}

// below is what the path of everything in dir starts with.
func below(dir string) string { return strings.TrimSuffix(dir, "/") + "/" }

// childOf is the direct child of dir that p is, or is inside of (deeper).
func childOf(dir, p string) (child string, deeper, ok bool) {
	rel, ok := strings.CutPrefix(p, below(dir))
	if !ok || rel == "" {
		return "", false, false
	}
	name, _, deeper := strings.Cut(rel, "/")
	return name, deeper, true
}

// mountPoints reads /proc/self/mountinfo; ok is false when it holds none, as
// where /proc is missing.
func mountPoints(info string) (points []string, ok bool) {
	for _, l := range strings.Split(info, "\n") {
		if f := strings.Fields(l); len(f) > 4 {
			points = append(points, octal.ReplaceAllStringFunc(f[4], func(o string) string {
				n, _ := strconv.ParseUint(o[1:], 8, 8) // the pattern is a byte
				return string([]byte{byte(n)})
			}))
		}
	}
	return points, len(points) > 0
}

// octal is how the kernel writes a space, tab, new line or backslash there.
var octal = regexp.MustCompile(`\\[0-3][0-7]{2}`)

// doubts are the folders whose size du got wrong.
type doubts struct {
	// locked could not be opened at all.
	locked map[string]bool
	// atLeast hold something that was not counted.
	atLeast map[string]bool
	// all is set when it is not known which folders those are.
	all bool
}

// skipped notes that du left out p, a path under root, and so a part of dir's
// subfolder of the same name. A subfolder that is p itself has no row at all.
func (d *doubts) skipped(root, p, dir string) {
	if child, deeper, ok := childOf(root, p); ok && deeper {
		d.atLeast[below(dir)+child] = true
	}
}

// readDoubts reads du's messages. known are the paths it printed a size for.
func readDoubts(dir, stderr string, known map[string]bool) *doubts {
	d := &doubts{locked: map[string]bool{}, atLeast: map[string]bool{}}
	for _, l := range strings.Split(stderr, "\n") {
		// A file deleted while du ran takes nothing away from the sum.
		if !strings.HasPrefix(l, "du: ") || strings.HasSuffix(l, ": No such file or directory") {
			continue
		}
		child, deeper, ok := blamed(dir, l, known)
		switch {
		case !ok:
			d.all = true
		case deeper:
			d.atLeast[child] = true
		default:
			d.locked[child] = true
		}
	}
	return d
}

// blamed is the folder a message of du is about: dir, or the subfolder that
// holds what it names. Of the two ways to quote a name (see quotedPath) the
// one that gives a folder du printed is right.
func blamed(dir, l string, known map[string]bool) (child string, deeper, ok bool) {
	i := strings.IndexAny(l, `'"`)
	if i < 0 {
		return "", false, false
	}
	var names []string
	if p, rest, ok := quotedPath(l[i:]); ok && strings.HasPrefix(rest, ": ") {
		names = append(names, p)
	}
	var old strings.Builder
	if rest, closed := unescape(&old, l[i+1:]); l[i] == '\'' && closed && strings.HasPrefix(rest, ": ") {
		names = append(names, old.String())
	}
	for _, p := range names {
		if p == dir {
			return dir, false, true
		}
		if name, deeper, ok := childOf(dir, p); ok && known[below(dir)+name] {
			return below(dir) + name, deeper, true
		}
	}
	// A plain name du printed no size for: a file in dir, or a folder time
	// ran out in. With a backslash it may be a folder read wrongly.
	if len(names) > 0 && !strings.Contains(l, `\`) {
		if name, deeper, ok := childOf(dir, names[0]); ok {
			return below(dir) + name, deeper, true
		}
	}
	return "", false, false
}

// quotedPath reads the name s starts with, quoted as GNU tools quote one in
// a message: like a shell, in single quotes, in double quotes when it holds
// an apostrophe, with bytes outside ASCII as octal in a $'\303' of their own.
// Before coreutils 8.25 it was all in one pair of single quotes, with the
// escapes that unescape reads. rest is what follows the name.
func quotedPath(s string) (name, rest string, ok bool) {
	var b strings.Builder
	for {
		switch {
		case strings.HasPrefix(s, "'"), strings.HasPrefix(s, `"`):
			text, after, closed := strings.Cut(s[1:], s[:1])
			if !closed {
				return "", "", false
			}
			b.WriteString(text)
			s = after
		case strings.HasPrefix(s, "$'"):
			after, closed := unescape(&b, s[2:])
			if !closed {
				return "", "", false
			}
			s = after
		case strings.HasPrefix(s, `\'`):
			b.WriteByte('\'')
			s = s[2:]
		default:
			return b.String(), s, ok
		}
		ok = true
	}
}

// escapes are the letters GNU tools use in $'…' besides octal bytes.
var escapes = map[byte]byte{
	'a': '\a', 'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t', 'v': '\v', '\\': '\\', '\'': '\'',
}

// unescape writes what s holds before the next bare apostrophe to b, its
// escapes read, and returns what follows that apostrophe.
func unescape(b *strings.Builder, s string) (rest string, closed bool) {
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\'':
			return s[i+1:], true
		case s[i] != '\\':
			b.WriteByte(s[i])
		case i+3 < len(s) && s[i+1] >= '0' && s[i+1] <= '3':
			n, err := strconv.ParseUint(s[i+1:i+4], 8, 8)
			if err != nil {
				return "", false
			}
			b.WriteByte(byte(n))
			i += 3
		case i+1 < len(s) && escapes[s[i+1]] != 0:
			b.WriteByte(escapes[s[i+1]])
			i++
		default:
			return "", false
		}
	}
	return "", false
}
