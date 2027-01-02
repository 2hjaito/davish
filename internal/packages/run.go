package packages

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/events"
	"davish/internal/shellx"
	"davish/internal/sudo"
)

// Root runs a command as root for a user who is not (sudo.Keeper, ADR 0018):
// as it is for a root login, through sudo without a password when sudo
// allows, else with the session's password.
type Root interface {
	Run(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error)
}

// RootStreamer is a Root that can hand a change's output back while it runs,
// which is what the panel fills up from (sudo.Keeper). A Root that cannot
// (a stand-in in a test, a host whose shell only runs a command to its end)
// is run the one-shot way: the change still happens, and what it printed
// appears when it is over.
type RootStreamer interface {
	Stream(ctx context.Context, serverID, app, line string, stdin []byte) (*audit.Stream, error)
}

// UseRoot lets Packages carry out a change on a host it cannot hand a command
// to a terminal on — a WSL distribution, which is reached with wsl.exe and has
// no sshd, so no PTY either — through r. On an SSH host the command still
// goes to a terminal for the user to run.
func (s *Service) UseRoot(r Root) { s.root = r }

// ChangeTimeout bounds a change. An upgrade that installs a kernel and
// rebuilds an initramfs takes minutes on a slow disk, and cutting the command
// short while dpkg is writing leaves the system half configured, so the bound
// is generous rather than tight.
const ChangeTimeout = 30 * time.Minute

// Progress is the packages:line payload: what a running change printed, a
// batch at a time. The panel fills up from these as the host prints, which is
// the difference between a window that looks stuck and one that shows work.
type Progress struct {
	ServerID string   `json:"serverID"`
	Lines    []string `json:"lines"`
}

// Stop is what a change the user stopped left running, as far as Davish could
// see. It is data rather than a sentence so that the window says it in the
// user's language, and so that a stop that did not work is not reported as one
// that did: wsl.exe wraps a process in a distribution, and ending the one does
// not always end the other.
type Stop struct {
	// Killed is whether the process Davish started ended, and how long it
	// took, in milliseconds.
	Killed bool  `json:"killed"`
	Waited int64 `json:"waited"`
	// Checked is whether the host could be asked what is still running: it
	// cannot when it has no pgrep.
	Checked bool `json:"checked"`
	// Left is what the host still ran the program as, a line each; empty
	// when nothing was running it.
	Left []string `json:"left"`
}

// Outcome is what a change ran, printed and exited with, as the panel shows
// it: the command, its output line by line, its error output and its exit
// code.
type Outcome struct {
	// Command is the command as it runs on the host, with the flags that
	// answer the manager's questions (PlanRun) and with sudo unless the login
	// is root: exactly the line the confirmation showed, from the same
	// builder (RunPlan), and never a tidied-up form of it.
	Command string `json:"command"`
	Stdout  string `json:"stdout"`
	// Stderr is what the command wrote on its error stream. A change that
	// ran live keeps the end of it (audit.StreamErrBytes): a panel shows the
	// error, not a log of one.
	Stderr string `json:"stderr"`
	// Notice is what the host's own program said about itself rather than
	// about the command — wsl.exe's note that a localhost proxy on this
	// computer is not mirrored into the distribution. It is kept out of
	// Stderr, where it reads as the reason a command failed, and shown once
	// as a hint; '' when the host said nothing of its own.
	Notice string `json:"notice"`
	Exit   int    `json:"exit"`
	// Stopped is set when the user stopped the change before it ended, and
	// says what became of the process; null otherwise.
	Stopped *Stop `json:"stopped,omitempty"`
	// MS is how long the command ran, in milliseconds.
	MS int64 `json:"ms"`
}

// Run carries out op on the named packages with manager, as root, and returns
// what it printed when the command is over. It is the way in for a host Davish
// cannot type a command into: the command comes from PlanRun — the same
// builder as PlanAction, with the flags that answer a package manager's
// questions in advance, since nothing here can answer them — and it is run
// through Root without any input of its own, so a program that asks anyway
// reads end of file and says so instead of waiting. The sudo the plan writes
// is dropped, because Root adds the privilege the way it does for every other
// app, and the run is recorded in the command log with its exit like any
// other.
//
// Run is what RunLive falls back to on a host whose root cannot keep a command
// running, and what a test uses to state one outcome at a time.
//
// Errors: SUDO_PASSWORD_REQUIRED when sudo asks and Davish has no password
// yet (the UI asks, then calls again); SUDO_PASSWORD_WRONG; CMD_NEEDS_ROOT
// when the user cannot use sudo at all. A command that ran and failed is
// Outcome.Exit, not an error.
func (s *Service) Run(ctx context.Context, serverID, manager, op string, names []string, root bool) (Outcome, error) {
	line, shown, err := changePlan(manager, op, names, root)
	if err != nil {
		return Outcome{}, err
	}
	if s.root == nil {
		return Outcome{}, apperr.New(apperr.CmdNeedsRoot, "this change needs root, and nothing here can run a command as root")
	}
	ctx, cancel := context.WithTimeout(ctx, ChangeTimeout)
	defer cancel()
	start := time.Now()
	// No input: stdin is end of file, never this process's own, so a program
	// that asks despite the flags above ends rather than holds the change.
	res, err := s.root.Run(ctx, serverID, app, line, nil)
	out := Outcome{
		Command: shown,
		Stdout:  string(res.Stdout),
		Stderr:  string(res.Stderr),
		Notice:  strings.Join(res.Notes, "\n"),
		Exit:    res.Exit,
		MS:      time.Since(start).Milliseconds(),
	}
	if err != nil {
		return out, err
	}
	return out, nil
}

// RunLive carries out op and reports what it prints while it runs, a batch of
// lines at a time as packages:line, so the panel shows the work instead of
// waiting for it: a package upgrade prints for minutes, and a window that says
// nothing for that long looks stuck. The command is run as Run runs it — same
// plan, same sudo, same recorded line — and the answer is the same Outcome.
//
// A host whose root cannot keep a command running takes the one-shot way
// (Run): nothing is reported until it ends, and the Outcome says what it
// printed.
//
// Errors are Run's, and PACKAGES_BUSY when this host already runs a change:
// two package managers on one host would fight over dpkg's lock.
func (s *Service) RunLive(ctx context.Context, serverID, manager, op string, names []string, root bool) (Outcome, error) {
	line, shown, err := changePlan(manager, op, names, root)
	if err != nil {
		return Outcome{}, err
	}
	if s.root == nil {
		return Outcome{}, apperr.New(apperr.CmdNeedsRoot, "this change needs root, and nothing here can run a command as root")
	}
	live, ok := s.root.(RootStreamer)
	if !ok {
		return s.Run(ctx, serverID, manager, op, names, root)
	}
	ctx, cancel := context.WithTimeout(ctx, ChangeTimeout)
	defer cancel()
	change := &running{cancel: cancel}
	if !s.begin(serverID, change) {
		return Outcome{}, apperr.New(apperr.PackagesBusy, "this host is already running a change")
	}
	defer s.end(serverID)

	start := time.Now()
	st, err := live.Stream(ctx, serverID, app, line, nil)
	if err != nil {
		return Outcome{Command: shown, MS: time.Since(start).Milliseconds()}, err
	}
	if !s.attach(serverID, st) {
		// Stopped between the plan and the start: the command runs to no end.
		st.Close() //nolint:errcheck,gosec // nothing was read from it
	}
	// The bound is a bound on every host: a shell that does not watch its
	// context (an SSH session) is ended here when the time is up, so a change
	// that hangs cannot hold the window past ChangeTimeout.
	watch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			st.Close() //nolint:errcheck,gosec // the reader gets the end of the output
		case <-watch:
		}
	}()
	defer close(watch)
	lines := s.pump(serverID, st)
	stoppedAt := time.Now()
	// A stopped command is given a bound to die in: a wsl.exe that refuses
	// must not hold the panel for ever, and the panel has to be able to say
	// that it did not end.
	var (
		code  int
		werr  error
		ended = true
	)
	if change.wasStopped() {
		code, ended, werr = waitWithin(st, s.stopWait())
	} else {
		code, werr = st.Wait()
	}
	waited := time.Since(stoppedAt)
	printed := strings.Join(lines, "\n")

	out := Outcome{
		Command: shown,
		Stdout:  printed,
		Stderr:  strings.TrimSpace(st.Err.Text()),
		Notice:  strings.Join(st.Notes(), "\n"),
		Exit:    code,
		MS:      time.Since(start).Milliseconds(),
	}
	if sudo.RefusedPassword(st.Err.Text()) {
		// The password the session kept is not the one sudo wants: forget it,
		// so the prompt asks again rather than failing the same way.
		s.forget(serverID)
		return out, apperr.New(apperr.SudoPasswordWrong, "sudo did not accept the password")
	}
	if change.wasStopped() {
		out.Exit = -1
		out.Stopped = s.whatIsLeft(ctx, serverID, manager, ended, waited)
		return out, nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		// The change ran into ChangeTimeout: what it printed is kept, and the
		// panel says the bound was reached rather than an exit code of -1.
		return out, apperr.Wrap(apperr.CmdTimeout, "the change did not finish in time", werr)
	}
	if werr != nil {
		return out, werr
	}
	return out, nil
}

// stopWait is how long a stopped command is given to end: stopGrace, unless a
// test sets it shorter.
func (s *Service) stopWait() time.Duration {
	if s.grace > 0 {
		return s.grace
	}
	return stopGrace
}

// waitWithin waits for the command to end, or gives up after d and says it did
// not. The wait itself goes on: whoever waits again, or the command log, gets
// the answer when the process is really gone.
func waitWithin(st *audit.Stream, d time.Duration) (code int, ended bool, err error) {
	type end struct {
		code int
		err  error
	}
	done := make(chan end, 1)
	go func() {
		c, e := st.Wait()
		done <- end{c, e}
	}()
	select {
	case e := <-done:
		return e.code, true, e.err
	case <-time.After(d):
		return -1, false, nil
	}
}

// Stop ends the change running on serverID, if any, and says whether there was
// one. What became of the process is in the Outcome the waiting call answers
// with (Outcome.Stopped): the command is left with what it had printed.
func (s *Service) Stop(serverID string) bool {
	s.runMu.Lock()
	change := s.running[serverID]
	if change != nil {
		change.mu.Lock()
		change.stopped = true
		st := change.stream
		change.mu.Unlock()
		if st != nil {
			st.Close() //nolint:errcheck,gosec // the reader gets the end of the output
		}
		change.cancel()
	}
	s.runMu.Unlock()
	return change != nil
}

// running is one change in flight on a host.
type running struct {
	cancel context.CancelFunc
	mu     sync.Mutex
	stream *audit.Stream
	// stopped is set by Stop, so the end knows the user asked for it.
	stopped bool
}

func (r *running) wasStopped() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stopped
}

// begin claims serverID for change; false when a change already runs there.
func (s *Service) begin(serverID string, change *running) bool {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.running == nil {
		s.running = map[string]*running{}
	}
	if _, ok := s.running[serverID]; ok {
		return false
	}
	s.running[serverID] = change
	return true
}

func (s *Service) end(serverID string) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	delete(s.running, serverID)
}

// attach gives change its stream, and answers false when Stop ran in between:
// the caller then ends the command at once.
func (s *Service) attach(serverID string, st *audit.Stream) bool {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	change := s.running[serverID]
	if change == nil {
		return false
	}
	change.mu.Lock()
	change.stream = st
	stopped := change.stopped
	change.mu.Unlock()
	return !stopped
}

// forget wipes the session's sudo password for the host (sudo.Keeper).
func (s *Service) forget(serverID string) {
	if f, ok := s.root.(interface{ Forget(serverID string) }); ok {
		f.Forget(serverID)
	}
}

// flushEvery is how often the lines a change printed, but has not reported
// yet, go to the window: often enough to look live, rarely enough that a
// command printing a thousand lines does not send a thousand events.
const flushEvery = 120 * time.Millisecond

// maxBatch caps one event; a flood past it waits for the next flush.
const maxBatch = 200

// pump reads what the command prints and reports it as it comes, and answers
// every line it read: the panel's text, in order, whatever the window did
// with the events.
func (s *Service) pump(serverID string, st *audit.Stream) []string {
	lines := make(chan string, 1024)
	go readLines(st, lines)

	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	var (
		printed []string
		pending []string
	)
	flush := func() {
		if len(pending) == 0 {
			return
		}
		if s.emit != nil {
			s.emit.Emit(events.PackagesLine, Progress{ServerID: serverID, Lines: pending})
		}
		pending = nil
	}
	for watching := true; watching; {
		select {
		case line, ok := <-lines:
			if !ok {
				watching = false
				break
			}
			printed = append(printed, line)
			pending = append(pending, line)
			if len(pending) >= maxBatch {
				flush()
			}
		case <-tick.C:
			flush()
		}
	}
	flush()
	return printed
}

// readLines sends each line the command prints, until its output ends. A
// carriage return ends a line as a newline does: a program drawing progress in
// place writes "\r", and a panel that showed it as one line would grow a
// paragraph of overwritten text.
func readLines(r io.Reader, out chan<- string) {
	defer close(out)
	var buf []byte
	chunk := make([]byte, 8192)
	for {
		n, err := r.Read(chunk)
		if n > 0 {
			buf = append(buf, chunk[:n]...)
			for {
				i := bytes.IndexAny(buf, "\r\n")
				// A "\r" with nothing after it may be the first half of
				// "\r\n" in the next read: wait for it.
				if i < 0 || (buf[i] == '\r' && i+1 == len(buf)) {
					break
				}
				line := string(buf[:i])
				next := i + 1
				if buf[i] == '\r' && buf[next] == '\n' {
					next++
				}
				buf = buf[next:]
				out <- line
			}
		}
		if err != nil {
			if len(buf) > 0 {
				out <- string(buf)
			}
			return
		}
	}
}

// stopGrace bounds how long a stopped command is given to end before the
// panel says it did not, and how long the host has to say what is still
// running the program.
const stopGrace = 10 * time.Second

// whatIsLeft says what a stopped change left behind: whether the process
// Davish started ended, and whether the host still runs the program. It does
// not guess — a stop through wsl.exe is not visible inside the distribution,
// so the distribution is asked, and when it cannot be asked the answer says so
// instead of claiming the command is gone.
func (s *Service) whatIsLeft(ctx context.Context, serverID, manager string, ended bool, waited time.Duration) *Stop {
	stop := &Stop{Killed: ended, Waited: waited.Milliseconds()}
	program, ok := programOf(manager)
	if !ok {
		return stop
	}
	// The change's own context is over — it was just stopped — so the question
	// gets one of its own, with the caller's values kept.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.stopWait())
	defer cancel()
	res, err := s.run.RunLine(ctx, serverID, app, leftLine(program))
	if err != nil || res.Exit == 127 {
		return stop
	}
	stop.Checked = true
	for _, line := range strings.Split(string(res.Stdout), "\n") {
		if text := strings.TrimSpace(line); text != "" {
			stop.Left = append(stop.Left, text)
		}
	}
	return stop
}

// programOf names the program a change runs, for looking for it afterwards.
func programOf(manager string) (string, bool) {
	switch family(manager) {
	case Apt:
		return "apt-get", true
	case Dnf:
		return "dnf", true
	case Yum:
		return "yum", true
	case Apk:
		return "apk", true
	case Zypper:
		return "zypper", true
	}
	return "", false
}

// leftLine lists what still runs program on the host. pgrep matches the
// program's name, not a command line, so the shell that ran it — and the
// "sudo" above that — is not reported as the change still running.
func leftLine(program string) string {
	return `command -v pgrep >/dev/null 2>&1 || exit 127; pgrep -a -- ` + shellx.Quote(program) + ` || true`
}

// changePlan builds a change's command once, so that the confirmation cannot
// promise one thing and the change run another: shown is the line as it runs
// on the host, sudo and all, and line is the same builder asked for the command
// as root runs it, so there is no sudo in it for Root to add a second time. Both
// come from PlanRun, so the flags are the same in both: the dialog is given
// shown through PackagesRunPlan, and the panel's Outcome.Command is that same
// string.
func changePlan(manager, op string, names []string, root bool) (line, shown string, err error) {
	if shown, err = PlanRun(manager, op, names, root); err != nil {
		return "", "", err
	}
	if line, err = PlanRun(manager, op, names, true); err != nil {
		return "", "", err
	}
	return line, shown, nil
}
