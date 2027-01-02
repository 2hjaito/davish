package audit

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// ClientSource hands out a server's live SSH client.
type ClientSource interface {
	Client(serverID string) (*ssh.Client, error)
}

// Shell runs one command line on a host, whichever way that host is reached:
// an SSH session on a server, or wsl.exe in a distribution of this computer.
// A non-zero exit is Result.Exit, not an error.
type Shell interface {
	Run(ctx context.Context, line string, stdin []byte) (Result, error)
}

// ShellSource hands out the shell of a server. Every module that only runs
// command lines asks this for the host, so the same app works on an SSH
// server and on a WSL distribution without knowing which it is; what a host
// cannot do (SFTP, tunnels, a PTY) is refused where it is asked for.
type ShellSource interface {
	Shell(serverID string) (Shell, error)
}

// sshShell runs lines over a server's SSH connection, as every server did
// before WSL existed.
type sshShell struct{ client *ssh.Client }

// NewSSHShell returns the shell of an SSH connection.
func NewSSHShell(client *ssh.Client) Shell { return sshShell{client: client} }

// Run runs line under sh on the server: a non-interactive sh with the folders
// sshd leaves out of PATH added back (see RemoteLine).
func (s sshShell) Run(ctx context.Context, line string, stdin []byte) (Result, error) {
	return run(ctx, s.client, RemoteLine(line), stdin)
}

// sshSource adapts a source of SSH connections to a ShellSource.
type sshSource struct{ conns ClientSource }

// SSHSource is the ShellSource of a set of SSH connections: every server it
// is asked about is reached over SSH. It is what a test or a caller that has
// no other kind of host passes to NewRunner.
func SSHSource(conns ClientSource) ShellSource { return sshSource{conns: conns} }

// Shell returns the shell of serverID, as an SSH host.
func (s sshSource) Shell(serverID string) (Shell, error) {
	client, err := s.conns.Client(serverID)
	if err != nil {
		return nil, err
	}
	return NewSSHShell(client), nil
}

// Result is what a finished command printed and how it exited.
type Result struct {
	Stdout []byte
	Stderr []byte
	Exit   int
	// Notes are what the host's own program said about itself while it ran
	// the command, taken off Stderr because it is not the command's error:
	// wsl.exe marks those lines "wsl: " (internal/wsl.SplitOwn). They are
	// kept so the caller can show them once, as a hint, rather than let them
	// read as the reason a command failed.
	Notes []string
}

// Runner runs one-shot commands on servers and records each one in the
// log, so services cannot run a command the user does not get to see.
type Runner struct {
	shells ShellSource
	log    *Log
	// slog, when set, gets every command too, for the support log file.
	slog *slog.Logger
}

// LogTo also writes every command, its exit and duration to l. Only the
// command line is written: never its input or output.
func (r *Runner) LogTo(l *slog.Logger) { r.slog = l }

// NewRunner creates a runner that records into log and runs its commands on
// the shells shells hands out: SSH hosts, WSL distributions, or both.
func NewRunner(shells ShellSource, log *Log) *Runner {
	return &Runner{shells: shells, log: log}
}

// Run executes cmd on serverID for app. A non-zero exit is not an error:
// it is in Result.Exit for the caller to interpret. The error is set only
// when the command could not run or finish.
func (r *Runner) Run(ctx context.Context, serverID, app string, cmd shellx.Command) (Result, error) {
	return r.RunLine(ctx, serverID, app, cmd.String())
}

// RunLine is Run for a command line already rendered by shellx, such as
// shellx.InDir or a few commands joined with &&. It must never contain
// text that did not go through shellx.
func (r *Runner) RunLine(ctx context.Context, serverID, app, line string) (Result, error) {
	return r.RunInput(ctx, serverID, app, line, nil)
}

// RunInput is RunLine with stdin, such as a new crontab for "crontab -".
// Only the command line is recorded, never the input.
func (r *Runner) RunInput(ctx context.Context, serverID, app, line string, stdin []byte) (Result, error) {
	shell, err := r.shells.Shell(serverID)
	if err != nil {
		return Result{}, err
	}
	start := time.Now()
	// The log keeps the line as written, without what the shell adds.
	res, err := shell.Run(ctx, line, stdin)
	exit := res.Exit
	if err != nil {
		exit = -1
	}
	r.record(ctx, serverID, app, line, start, exit, err, stdin)
	return res, err
}

// Stream starts line and hands its output back as it comes, for a command
// that keeps running while someone watches it (Packages, whose panel fills up
// as the change prints). The command is recorded in the log when it ends, with
// its exit code, exactly as RunInput records a one-shot command: call Wait on
// the stream, which is what asks for the code and writes the entry.
//
// Errors: CONN_NOT_CONNECTED when the host is not up, CMD_FAILED when its
// shell cannot keep a command running — the caller then runs it the one-shot
// way, where a shell that only knows how to Run still works.
func (r *Runner) Stream(ctx context.Context, serverID, app, line string, stdin []byte) (*Stream, error) {
	shell, err := r.shells.Shell(serverID)
	if err != nil {
		return nil, err
	}
	keeper, ok := shell.(Streamer)
	if !ok {
		return nil, apperr.New(apperr.CmdFailed, "this host cannot keep a command running")
	}
	start := time.Now()
	st, err := keeper.Stream(ctx, line, stdin)
	if err != nil {
		r.record(ctx, serverID, app, line, start, -1, err, stdin)
		return nil, err
	}
	st.AfterEnd(func(exit int, err error) {
		r.record(ctx, serverID, app, line, start, exit, err, stdin)
	})
	return st, nil
}

// record writes one command into the support log, when there is one, and into
// the command log. The input's size only: never the input or the output.
func (r *Runner) record(ctx context.Context, serverID, app, line string, start time.Time, exit int, err error, stdin []byte) {
	if isBackground(ctx) {
		return
	}
	if r.slog != nil {
		attrs := []any{"server", serverID, "app", app, "exit", exit, "ms", time.Since(start).Milliseconds(), "cmd", clip(redactURL(line))}
		if err != nil {
			attrs = append(attrs, "err", err.Error())
			r.slog.Warn("command failed", attrs...)
		} else {
			r.slog.Info("command", attrs...)
		}
	}
	r.log.Add(Entry{
		Time:     start.UnixMilli(),
		ServerID: serverID,
		App:      app,
		Command:  line,
		Exit:     exit,
		DurMs:    time.Since(start).Milliseconds(),
		Mutating: IsChanging(ctx),
		Input:    len(stdin) > 0 && !passwordStdin(ctx),
	})
}

// RemoteLine is the command line sent to sshd for line, a line written for
// sh. sshd hands it to the user's login shell, which may be zsh (no word
// splitting of $vars) or fish (other syntax altogether), so it runs under
// sh whatever that shell is, with the folders sshd leaves out of PATH.
func RemoteLine(line string) string {
	return shellx.Cmd("sh", "-c", WithPath(line)).String()
}

// WithPath is line as a non-login sh needs it: the folders pathDirs names
// are added to PATH, since a shell started without a login reads no profile
// and starts with the PATH sshd or wsl.exe gives it. Both the SSH shell and
// the WSL shell run it, so a command behaves the same on a server and in a
// distribution, and neither has to read a login profile whose output would
// land in the middle of the records the command prints.
func WithPath(line string) string { return pathSetup("/share") + line }

// pathDirs hold programs that a command's PATH often lacks: sshd gives it
// a compiled-in PATH, often /usr/bin:/bin, not the one a login shell builds
// from /etc/profile, so Docker in /usr/local/bin (Synology), the sbin
// tools and Entware's /opt/bin were "not installed" (#344, #263). They go
// after the server's own folders, which keep their precedence.
const pathDirs = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/sbin:/opt/bin:/opt/sbin"

// qnapVolumes match the volume roots in a QNAP's /share. App Center apps
// live in a volume's .qpkg, Container Station's docker in its bin (#344).
// Shares are links in /share too and are left out: anyone who can write to
// a share could put a "docker" there.
var qnapVolumes = []string{"CACHEDEV*_DATA", "MD*_DATA", "ZFS*_DATA"}

// pathSetup is the sh that extends PATH, with share standing for /share.
// An unset or empty PATH gains no empty entry, which sh would read as the
// current folder.
func pathSetup(share string) string {
	var globs []string
	for _, v := range qnapVolumes {
		globs = append(globs, shellx.Quote(share)+"/"+v+"/.qpkg/container-station/bin")
	}
	return `PATH="${PATH:+$PATH:}` + pathDirs + `"; ` +
		`for d in ` + strings.Join(globs, " ") + `; do [ -d "$d" ] && PATH="$PATH:$d"; done; export PATH; `
}

// userinfo matches the user:token part of a URL in a command line.
var userinfo = regexp.MustCompile(`(://)[^/@\s'"]+@`)

// redactURL hides the user:token part of any URL in s, so a clone URL
// with a token does not reach the log.
func redactURL(s string) string {
	return userinfo.ReplaceAllString(s, "${1}***@")
}

func clip(s string) string {
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}

// DefaultTimeout bounds a command whose caller set no deadline: nothing a
// service runs should take longer, and a server that never answers must
// not leave a window loading for ever. Longer work sets its own deadline.
const DefaultTimeout = 3 * time.Minute

// run executes line and returns when it finishes or ctx ends, whichever
// comes first. On a timeout it does not wait for the server: closing the
// session can hang as long as the command does (a stuck command, or a
// shell startup file that never returns), so the session is closed in the
// background and the caller gets CMD_TIMEOUT at once.
func run(ctx context.Context, client *ssh.Client, line string, stdin []byte) (Result, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultTimeout)
		defer cancel()
	}
	type outcome struct {
		res Result
		err error
	}
	done := make(chan outcome, 1)
	var (
		mu        sync.Mutex
		sess      *ssh.Session
		abandoned bool
	)
	go func() {
		// Opening a session is a round trip too, and can hang the same way.
		s, err := client.NewSession()
		if err != nil {
			done <- outcome{err: apperr.Session(err)}
			return
		}
		mu.Lock()
		if abandoned {
			mu.Unlock()
			s.Close() //nolint:errcheck,gosec // nobody waits for it
			return
		}
		sess = s
		mu.Unlock()
		defer s.Close() //nolint:errcheck // closed either way
		var stdout, stderr bytes.Buffer
		if stdin != nil {
			s.Stdin = bytes.NewReader(stdin)
		}
		s.Stdout = &stdout
		s.Stderr = &stderr
		err = s.Run(line)
		res := Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
		var exit *ssh.ExitError
		switch {
		case err == nil:
			done <- outcome{res: res}
		case errors.As(err, &exit):
			res.Exit = exit.ExitStatus()
			done <- outcome{res: res}
		default:
			done <- outcome{err: apperr.Wrap(apperr.ConnNotConnected, "command did not finish", err)}
		}
	}()

	select {
	case o := <-done:
		return o.res, o.err
	case <-ctx.Done():
		mu.Lock()
		abandoned = true
		if sess != nil {
			go sess.Close() //nolint:errcheck,gosec // may block until the server lets go
		}
		mu.Unlock()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Result{}, apperr.Wrap(apperr.CmdTimeout, "the server did not finish the command in time", ctx.Err())
		}
		return Result{}, ctx.Err()
	}
}
