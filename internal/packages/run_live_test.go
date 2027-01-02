package packages

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/events"
)

// live stands in for sudo.Keeper on a host whose shell keeps a command
// running: the test prints through out while the change is under way, as
// wsl.exe hands the distribution's output over.
type live struct {
	mu   sync.Mutex
	line string
	pw   *io.PipeWriter
	// started is closed once the command was started.
	started chan struct{}
	// code is the exit code a command that ends by itself ends with; a
	// stopped one gets -1 from stop.
	code chan int
	// dead makes a stopped command refuse to end, as a wsl.exe that holds its
	// child does.
	dead bool
	// tail and own are the command's error output and the host's own words.
	tail *audit.Tail
	own  *audit.Tail
	// forgo is who the session's sudo password was forgotten for.
	forgo []string
	// stdin is what the command was given, kept to see it wiped.
	stdin []byte
}

func newLive() *live {
	return &live{
		started: make(chan struct{}),
		code:    make(chan int, 1),
		tail:    audit.NewTail(4096),
		own:     audit.NewTail(4096),
	}
}

func (l *live) Run(_ context.Context, _, _, line string, stdin []byte) (audit.Result, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.line, l.stdin = line, stdin
	return audit.Result{}, nil
}

func (l *live) Forget(serverID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forgo = append(l.forgo, serverID)
}

func (l *live) Stream(_ context.Context, _, _, line string, stdin []byte) (*audit.Stream, error) {
	l.mu.Lock()
	l.line, l.stdin = line, stdin
	pr, pw := io.Pipe()
	l.pw = pw
	l.mu.Unlock()
	close(l.started)
	stopped := make(chan int, 1)
	st := audit.NewStream(pr, l.tail, func() {
		pw.CloseWithError(io.ErrClosedPipe) //nolint:errcheck,gosec // the reader is done
		l.mu.Lock()
		dead := l.dead
		l.mu.Unlock()
		if !dead {
			stopped <- -1
		}
	}).WithOwn(l.own)
	return st.WithExit(func() (int, error) {
		select {
		case code := <-l.code:
			return code, nil
		case code := <-stopped:
			return code, nil
		}
	}), nil
}

// out is the command's output, once it has been started.
func (l *live) out() *io.PipeWriter {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pw
}

// print writes a line of the command's output.
func (l *live) print(t *testing.T, line string) {
	t.Helper()
	if _, err := io.WriteString(l.out(), line+"\n"); err != nil {
		t.Fatal(err)
	}
}

// ran is what the command was started as.
func (l *live) ran() (string, []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.line, l.stdin
}

func (l *live) forgotten() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.forgo...)
}

// told records what the window was told while the change ran.
type told struct {
	mu  sync.Mutex
	got []string
}

func (l *told) Emit(name string, payload any) {
	p, ok := payload.(Progress)
	if name != events.PackagesLine || !ok {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.got = append(l.got, p.Lines...)
}

func (l *told) has(line string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, got := range l.got {
		if got == line {
			return true
		}
	}
	return false
}

func (l *told) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.got...)
}

// waitFor waits for what a running change does in the background.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("waited 3 s for %s", what)
}

// probe stands in for the runner that asks the host afterwards what still runs
// the program.
type probe struct {
	mu    sync.Mutex
	line  string
	calls int
	res   audit.Result
}

func (p *probe) RunLine(_ context.Context, _, _, line string) (audit.Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.line = line
	p.calls++
	return p.res, nil
}

func (p *probe) asked() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.line
}

// busy says whether a change is in flight on a host.
func (s *Service) busy(serverID string) bool {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	_, ok := s.running[serverID]
	return ok
}

// The defect this closes: a change runs for minutes and the panel said
// nothing until it ended, so a window that was working looked stuck. What the
// command prints reaches the window while it runs, and the same lines come
// back in the Outcome when it ends.
func TestARunningChangeReportsItsLinesWhileItRuns(t *testing.T) {
	l := newLive()
	said := &told{}
	s := New(nil, said)
	s.UseRoot(l)

	type answer struct {
		out Outcome
		err error
	}
	done := make(chan answer, 1)
	go func() {
		out, err := s.RunLive(context.Background(), "wsl", Apt, OpUpgradeAll, nil, false)
		done <- answer{out, err}
	}()
	<-l.started

	// The first line is in the window before the command has ended: nothing
	// here waits for the end.
	l.print(t, "Reading package lists...")
	waitFor(t, "the first line in the window", func() bool { return said.has("Reading package lists...") })

	l.print(t, "Building dependency tree...")
	waitFor(t, "the second line in the window", func() bool { return said.has("Building dependency tree...") })

	// It ends: the panel gets the whole text, in order, from the outcome.
	l.out().Close() //nolint:errcheck,gosec // the command's output is over
	l.code <- 0
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	want := "Reading package lists...\nBuilding dependency tree..."
	if got.out.Stdout != want {
		t.Errorf("stdout = %q; want %q", got.out.Stdout, want)
	}
	if got.out.Exit != 0 || got.out.Stopped != nil {
		t.Errorf("exit = %d, stopped = %+v; want 0 and no stop", got.out.Exit, got.out.Stopped)
	}
	// The command is the one the confirmation showed, with sudo; the line run
	// is the same without it, because the keeper adds the privilege.
	if !strings.HasPrefix(got.out.Command, "sudo ") {
		t.Errorf("command = %q; want it as a person would type it", got.out.Command)
	}
	if line, _ := l.ran(); strings.HasPrefix(line, "sudo ") || !strings.Contains(line, "apt-get upgrade") {
		t.Errorf("ran %q; want the plan's line without sudo", line)
	}
}

// A program drawing progress in place writes "\r"; the panel shows each step
// as its own line rather than one overwritten paragraph.
func TestAProgressLineDrawnInPlaceIsOneLine(t *testing.T) {
	pr, pw := io.Pipe()
	got := make(chan string, 16)
	go readLines(pr, got)
	_, _ = io.WriteString(pw, "10%\r50%\r100%\ndone\n")
	pw.Close() //nolint:errcheck,gosec // the output is over
	var all []string
	for line := range got {
		all = append(all, line)
	}
	want := "10%|50%|100%|done|"
	if strings.Join(all, "|")+"|" != want {
		t.Errorf("lines = %q; want %q", all, want)
	}
}

// Stopping a change keeps what it had printed, says it was stopped, and says
// what the host still runs — the difference between "stopped" and "asked to
// stop".
func TestStoppingAChangeKeepsWhatItPrintedAndSaysWhatIsLeft(t *testing.T) {
	l := newLive()
	said := &told{}
	s := New(nil, said)
	s.UseRoot(l)
	s.grace = 300 * time.Millisecond
	ask := &probe{res: audit.Result{Stdout: []byte("4242 apt-get upgrade\n")}}
	s.run = ask

	done := make(chan Outcome, 1)
	go func() {
		out, _ := s.RunLive(context.Background(), "wsl", Apt, OpUpgradeAll, nil, false)
		done <- out
	}()
	<-l.started
	l.print(t, "Unpacking linux-image (5.15.0-91)")
	waitFor(t, "the line in the window", func() bool { return said.has("Unpacking linux-image (5.15.0-91)") })

	if !s.Stop("wsl") {
		t.Fatal("Stop said there was no change to stop")
	}
	out := <-done
	if out.Stdout != "Unpacking linux-image (5.15.0-91)" {
		t.Errorf("stdout = %q; the lines printed before the stop are kept", out.Stdout)
	}
	if out.Exit != -1 {
		t.Errorf("exit = %d; a stopped command has no exit code of its own", out.Exit)
	}
	if out.Stopped == nil {
		t.Fatal("the outcome does not say the change was stopped")
	}
	if !out.Stopped.Killed {
		t.Error("killed = false; the process ended when it was stopped")
	}
	// The host is asked, in its own words, what still runs the program.
	if got := ask.asked(); !strings.HasSuffix(got, "pgrep -a -- apt-get || true") {
		t.Errorf("asked the host %q; want it to look for the program", got)
	}
	if !out.Stopped.Checked || len(out.Stopped.Left) != 1 || out.Stopped.Left[0] != "4242 apt-get upgrade" {
		t.Errorf("stopped = %+v; want what the host listed", out.Stopped)
	}
	if s.Stop("wsl") {
		t.Error("Stop found a change that had already ended")
	}
}

// A stop that did not work is not reported as one that did: when the process
// will not end, the panel says so, and the host is still asked what it runs.
func TestAStopThatDidNotWorkSaysSo(t *testing.T) {
	l := newLive()
	s := New(nil, &told{})
	s.UseRoot(l)
	s.grace = 100 * time.Millisecond
	s.run = &probe{res: audit.Result{Stdout: []byte("99 apt-get upgrade\n")}}

	done := make(chan Outcome, 1)
	go func() {
		out, _ := s.RunLive(context.Background(), "wsl", Apt, OpUpgradeAll, nil, false)
		done <- out
	}()
	<-l.started
	l.mu.Lock()
	l.dead = true
	l.mu.Unlock()
	s.Stop("wsl")

	out := <-done
	if out.Stopped == nil || out.Stopped.Killed {
		t.Fatalf("stopped = %+v; want a stop that did not end the process", out.Stopped)
	}
	if !out.Stopped.Checked || len(out.Stopped.Left) != 1 {
		t.Errorf("stopped = %+v; a process that did not end is still listed", out.Stopped)
	}
}

// When the host cannot be asked — no pgrep — the outcome does not pretend the
// command is gone: Checked says the question went unanswered.
func TestAStopOnAHostThatCannotBeAsked(t *testing.T) {
	l := newLive()
	s := New(nil, &told{})
	s.UseRoot(l)
	s.grace = 300 * time.Millisecond
	s.run = &probe{res: audit.Result{Exit: 127}}
	done := make(chan Outcome, 1)
	go func() {
		out, _ := s.RunLive(context.Background(), "wsl", Apt, OpRefresh, nil, false)
		done <- out
	}()
	<-l.started
	s.Stop("wsl")
	out := <-done
	if out.Stopped == nil || out.Stopped.Checked {
		t.Fatalf("stopped = %+v; want Checked false when pgrep is missing", out.Stopped)
	}
}

// A host whose shell only runs a command to its end still changes packages:
// the blocking way is kept as the fallback, and the outcome says what it
// printed.
func TestAHostThatCannotStreamRunsTheChangeToItsEnd(t *testing.T) {
	said := &told{}
	s := New(nil, said)
	s.UseRoot(&asRoot{res: audit.Result{Stdout: []byte("done\n"), Exit: 0}})

	out, err := s.RunLive(context.Background(), "wsl", Apt, OpRefresh, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if out.Stdout != "done\n" || out.Exit != 0 {
		t.Errorf("outcome = %+v; want what the one-shot run printed", out)
	}
	if len(said.all()) != 0 {
		t.Errorf("the window was told %q; a host that cannot stream reports nothing until the end", said.all())
	}
}

// Two changes at once on one host would fight over dpkg's lock: the second is
// refused while the first runs, and the host is free again once it ended.
func TestASecondChangeOnTheSameHostIsRefused(t *testing.T) {
	l := newLive()
	s := New(nil, &told{})
	s.UseRoot(l)
	done := make(chan Outcome, 1)
	go func() {
		out, _ := s.RunLive(context.Background(), "wsl", Apt, OpRefresh, nil, false)
		done <- out
	}()
	<-l.started

	if _, err := s.RunLive(context.Background(), "wsl", Apt, OpRefresh, nil, false); codeOf(err) != apperr.PackagesBusy {
		t.Fatalf("code = %q, %v; want PACKAGES_BUSY", codeOf(err), err)
	}
	l.out().Close() //nolint:errcheck,gosec // the output is over
	l.code <- 0
	<-done
	if s.busy("wsl") {
		t.Error("the host is still busy after its change ended")
	}
}

// sudo turning the password down is not a change that ran: the password is
// forgotten so the prompt asks again, and sudo's own words are the error.
func TestARefusedPasswordIsForgottenAndSaid(t *testing.T) {
	l := newLive()
	s := New(nil, &told{})
	s.UseRoot(l)
	// sudo says it at the start of the command, before any output.
	l.tail.Write([]byte("sudo: 1 incorrect password attempt\n")) //nolint:errcheck,gosec // a tail never fails

	done := make(chan error, 1)
	go func() {
		_, err := s.RunLive(context.Background(), "wsl", Apt, OpRefresh, nil, false)
		done <- err
	}()
	<-l.started
	l.out().Close() //nolint:errcheck,gosec // the output is over
	l.code <- 1
	if err := <-done; codeOf(err) != apperr.SudoPasswordWrong {
		t.Fatalf("code = %q, %v; want SUDO_PASSWORD_WRONG", codeOf(err), err)
	}
	if got := l.forgotten(); len(got) != 1 || got[0] != "wsl" {
		t.Errorf("forgotten = %q; want the host's password thrown away once", got)
	}
}

// sudo's own line is not the command's error, and the host's note about itself
// is shown once, as a hint.
func TestAHostsOwnWordsAreAHintNotAnError(t *testing.T) {
	l := newLive()
	s := New(nil, &told{})
	s.UseRoot(l)
	done := make(chan Outcome, 1)
	go func() {
		out, _ := s.RunLive(context.Background(), "wsl", Apt, OpRefresh, nil, false)
		done <- out
	}()
	<-l.started
	l.tail.Write([]byte("W: Skipping acquire of configured file\n"))                      //nolint:errcheck,gosec // a tail never fails
	l.own.Write([]byte("wsl: Localhost proxy detected\nwsl: Localhost proxy detected\n")) //nolint:errcheck,gosec // a tail never fails
	l.out().Close()                                                                       //nolint:errcheck,gosec // the output is over
	l.code <- 0

	out := <-done
	if out.Stderr != "W: Skipping acquire of configured file" {
		t.Errorf("stderr = %q; want the command's own line", out.Stderr)
	}
	if out.Notice != "wsl: Localhost proxy detected" {
		t.Errorf("notice = %q; want the host's line once", out.Notice)
	}
}

// A change that runs past its bound is ended and named as such: the panel gets
// what it printed and CMD_TIMEOUT, not an exit code of -1 with no reason.
func TestAChangeThatRunsTooLongIsEndedAndSaid(t *testing.T) {
	l := newLive()
	s := New(nil, &told{})
	s.UseRoot(l)
	// ChangeTimeout is 30 minutes; a parent with an earlier deadline is what
	// a test can wait for.
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := s.RunLive(ctx, "wsl", Apt, OpUpgradeAll, nil, false)
		done <- err
	}()
	<-l.started
	l.print(t, "Unpacking linux-image (5.15.0-91)")

	select {
	case err := <-done:
		if codeOf(err) != apperr.CmdTimeout {
			t.Fatalf("code = %q, %v; want CMD_TIMEOUT", codeOf(err), err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a change past its bound was not ended")
	}
	if s.busy("wsl") {
		t.Error("the host is still busy after the timeout")
	}
}
