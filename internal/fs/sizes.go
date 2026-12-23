package fs

import (
	"context"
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
	// AtLeast is set when something inside could not be read.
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
	// reached. Otherwise it is on another disk.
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

// sizesLine measures dir's subfolders on its own filesystem (-x), adding up
// what the Size column shows for files: -b counts content, not disk blocks,
// and -l counts a hard-linked file in every folder that has it, or all
// backups but the first would look empty. -D follows dir itself when it is a
// link. Records end with NUL (-0), so a name with a new line forges no row.
// The C locale keeps du's messages in the words parseSizes reads.
//
// Closing the SSH session does not end du: it would read on until its
// timeout, one more for each folder passed through. So a loop beside it
// writes a NUL every second, an empty record to parseSizes. That write fails
// once nobody listens; the loop then ends du, and itself.
func sizesLine(dir string) string {
	du := shellx.Cmd("timeout", strconv.Itoa(int(sizesTimeout/time.Second)),
		"du", "-b", "-l", "-D", "-x", "-d", "1", "-0", "--", dir).String()
	return `export LC_ALL=C; ` + du + ` & p=$!; ` +
		`(trap '' PIPE; while sleep 1 >/dev/null 2>&1 && kill -0 $p 2>/dev/null; do printf '\0' 2>/dev/null || { kill $p; exit; }; done) & w=$!; ` +
		`wait $p; s=$?; kill $w 2>/dev/null; exit $s`
}

// parseSizes reads what sizesLine printed. du gives a folder it could not
// open the size of its bare entry, so its messages decide which sizes hold.
func parseSizes(dir string, res audit.Result) (FolderSizes, error) {
	out := FolderSizes{Folders: []FolderSize{}, Locked: []string{}, Partial: res.Exit == 124}
	doubt := readDoubts(dir, string(res.Stderr))
	out.Locked = append(out.Locked, doubt.locked...)
	locked := map[string]bool{}
	for _, p := range doubt.locked {
		locked[p] = true
	}
	finished := false
	for _, rec := range strings.Split(string(res.Stdout), "\x00") {
		num, p, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(num, 10, 64)
		if err != nil {
			continue
		}
		if p == dir {
			finished = true
			continue
		}
		if !locked[p] {
			out.Folders = append(out.Folders, FolderSize{Path: p, Size: n, AtLeast: doubt.all || doubt.atLeast[p]})
		}
	}
	// du names dir last. Without it, and in time, du did not run: its
	// options are GNU's.
	if !finished && !out.Partial {
		return FolderSizes{}, apperr.New(apperr.CmdFailed, firstLine(res.Stderr))
	}
	return out, nil
}

// doubts are the folders whose size du got wrong.
type doubts struct {
	// locked could not be opened at all.
	locked []string
	// atLeast hold something that could not be read.
	atLeast map[string]bool
	// all is set by a message that names no folder.
	all bool
}

func readDoubts(dir, stderr string) doubts {
	d := doubts{atLeast: map[string]bool{}}
	prefix := strings.TrimSuffix(dir, "/") + "/"
	for _, l := range strings.Split(stderr, "\n") {
		// A file deleted while du ran takes nothing away from the sum.
		if !strings.HasPrefix(l, "du: ") || strings.HasSuffix(l, ": No such file or directory") {
			continue
		}
		var p string
		ok := false
		if i := strings.IndexAny(l, `'"`); i >= 0 {
			p, _, ok = quotedPath(l[i:])
		}
		if ok && p == dir {
			d.locked = append(d.locked, dir)
			continue
		}
		rel, below := strings.CutPrefix(p, prefix)
		if !ok || !below {
			d.all = true
			continue
		}
		child, _, deeper := strings.Cut(rel, "/")
		if deeper {
			d.atLeast[prefix+child] = true
		} else {
			d.locked = append(d.locked, p)
		}
	}
	return d
}

// quotedPath reads the name s starts with, quoted as GNU tools quote one in
// a message: like a shell, in single quotes, in double quotes when it holds
// an apostrophe, with bytes outside ASCII as octal in a $'\303' of their own.
// rest is what follows the name.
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

// unescape writes the inside of $'…' to b and returns what follows it.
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
