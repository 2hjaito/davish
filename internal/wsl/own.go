package wsl

import (
	"bytes"
	"strings"
)

// ownPrefix marks a line that wsl.exe wrote about itself rather than the
// command it ran: "wsl: " — the prefix stays the same in every language,
// the words after it are translated. The usual one is a note that a
// localhost proxy is configured on this computer but is not mirrored into
// the distribution (WSL in NAT mode), which says nothing about the command
// and reads as its reason for failing when it is shown beside the command's
// own errors.
const ownPrefix = "wsl:"

// SplitOwn takes wsl.exe's own messages off the error stream of a command it
// ran. kept is what the command said, byte for byte, minus those lines; own
// is what wsl.exe said about itself, each message once, in the order it said
// them.
//
// The prefix is what tells the two apart: only a program that printed "wsl:"
// at the start of a line would be mistaken for wsl.exe. Nothing else of the
// command's output is touched, so apt's own "E:" and "W:" lines, and dpkg's
// word on a configuration file it kept, come through as they came.
func SplitOwn(stderr []byte) (kept []byte, own []string) {
	var b bytes.Buffer
	seen := make(map[string]bool)
	for _, line := range splitting(stderr) {
		text := strings.TrimSpace(string(line))
		if !isOwn(text) {
			b.Write(line)
			continue
		}
		if !seen[text] {
			seen[text] = true
			own = append(own, text)
		}
	}
	return b.Bytes(), own
}

// splitting cuts b at the newlines, keeping each line's own ending, so
// joining the result gives b back exactly.
func splitting(b []byte) [][]byte {
	var lines [][]byte
	for len(b) > 0 {
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			lines = append(lines, b[:i+1])
			b = b[i+1:]
			continue
		}
		lines = append(lines, b)
		break
	}
	return lines
}

// isOwn tells whether a line is wsl.exe's own, by its prefix.
func isOwn(line string) bool {
	return len(line) >= len(ownPrefix) &&
		strings.EqualFold(line[:len(ownPrefix)], ownPrefix)
}
