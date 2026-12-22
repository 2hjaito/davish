// Package platform tells what kind of operating system a server runs, so
// each app can pick commands that exist there, and builds the command line
// that runs a PowerShell script on a Windows server.
package platform

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// OS is the operating system family of a server.
type OS string

// Platforms Detect can report.
const (
	Linux   OS = "linux"
	Windows OS = "windows"
	Darwin  OS = "darwin"
	FreeBSD OS = "freebsd"
	Unknown OS = "unknown"
)

// Cell holds a server's OS from the moment it is known. Detection runs in the
// background after a server connects, so readers either take what is there
// (Get) or wait for it (Wait).
type Cell struct {
	once sync.Once
	done chan struct{}
	os   OS
}

// NewCell creates an empty cell.
func NewCell() *Cell { return &Cell{done: make(chan struct{})} }

// Set records the OS and wakes every waiter. Only the first call counts;
// Unknown is an answer too (the probe ran and learned nothing).
func (c *Cell) Set(os OS) {
	c.once.Do(func() {
		c.os = os
		close(c.done)
	})
}

// Get returns the OS, or Unknown while detection has not finished.
func (c *Cell) Get() OS {
	select {
	case <-c.done:
		return c.os
	default:
		return Unknown
	}
}

// Wait blocks until the OS is set or ctx ends, and returns what Get would.
func (c *Cell) Wait(ctx context.Context) OS {
	select {
	case <-c.done:
		return c.os
	case <-ctx.Done():
		return Unknown
	}
}

// DetectTimeout bounds the whole detection: a login shell that never
// returns must not keep the server from connecting.
const DetectTimeout = 5 * time.Second

// Probe is how Detect asks the server. Both functions may fail; a failure
// is an answer too (cmd.exe has no uname).
type Probe struct {
	// Uname returns the output of `uname -s`.
	Uname func(ctx context.Context) (string, error)
	// Home returns the SFTP path of the login directory, such as
	// /home/ann or /C:/Users/ann.
	Home func(ctx context.Context) (string, error)
}

// winPath matches the SFTP form of a Windows path, which Windows OpenSSH
// serves as /C:/Users/ann.
var winPath = regexp.MustCompile(`^/[A-Za-z]:([/\\]|$)`)

// WindowsPath tells whether p, as an SFTP server gives it, is a Windows path:
// Windows OpenSSH serves C:\Users\ann as /C:/Users/ann.
func WindowsPath(p string) bool {
	return winPath.MatchString(strings.TrimSpace(p))
}

// Detect works out the server's OS. It does not depend on the login shell:
// uname works in every POSIX shell, and the SFTP path shape tells Windows
// apart when the shell is cmd.exe or PowerShell. Unknown means neither
// answered in time.
func Detect(ctx context.Context, p Probe) OS {
	ctx, cancel := context.WithTimeout(ctx, DetectTimeout)
	defer cancel()

	if p.Uname != nil {
		if out, err := p.Uname(ctx); err == nil {
			if os := fromUname(out); os != Unknown {
				return os
			}
		}
	}
	if ctx.Err() == nil && p.Home != nil {
		if home, err := p.Home(ctx); err == nil && WindowsPath(home) {
			return Windows
		}
	}
	return Unknown
}

// fromUname maps `uname -s`. Git for Windows, MSYS2 and Cygwin report their
// own names, but the machine is still Windows: they have no real /proc.
func fromUname(out string) OS {
	s := strings.TrimSpace(out)
	switch {
	case s == "Linux":
		return Linux
	case s == "Darwin":
		return Darwin
	case s == "FreeBSD":
		return FreeBSD
	case strings.HasPrefix(s, "MINGW"), strings.HasPrefix(s, "MSYS"), strings.HasPrefix(s, "CYGWIN"):
		return Windows
	}
	return Unknown
}

// PowerShell returns the command line that runs script in Windows
// PowerShell 5.1 and the stdin to give it. The command is a tiny bootstrap
// that reads the script from stdin: it stays far below cmd.exe's 8191
// character limit, needs no quoting, and runs the same from cmd.exe,
// PowerShell or a POSIX default shell.
func PowerShell(script string) (command string, stdin string) {
	const bootstrap = `$s=[Console]::In.ReadToEnd();& ([scriptblock]::Create($s))`
	return "powershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -EncodedCommand " +
		encodeCommand(bootstrap), script
}

// encodeCommand is PowerShell's -EncodedCommand form: UTF-16LE in base64.
func encodeCommand(s string) string {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = binary.LittleEndian.AppendUint16(b, c)
	}
	return base64.StdEncoding.EncodeToString(b)
}
