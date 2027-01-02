// Package sudo runs commands as root for a user who is not, with the sudo
// password typed once per session and kept in memory only (ADR 0018).
//
// The password goes to sudo on stdin, never on a command line, so it is in
// neither the audit log nor ps. It is wiped when the connection drops, the
// app locks, the server is removed, or the user asks.
package sudo

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"time"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/conn"
	"davish/internal/events"
	"davish/internal/lock"
	"davish/internal/shellx"
)

// Runner runs a command on a server and records it in the audit log.
type Runner interface {
	RunInput(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error)
}

// Streamer starts a command that keeps running and hands its output back as
// it comes, recording it in the audit log when it ends (audit.Runner).
type Streamer interface {
	Stream(ctx context.Context, serverID, app, line string, stdin []byte) (*audit.Stream, error)
}

// How a server's user reaches root.
const (
	// Root: the user is root, commands run as they are.
	Root = "root"
	// NoPassword: sudo runs without asking.
	NoPassword = "nopassword"
	// Password: sudo asks, and Davish has no password for it yet.
	Password = "password"
	// Ready: sudo asks, and Davish has the password for this session.
	Ready = "ready"
	// Unlikely: sudo asks, but the user is in no group that usually may
	// use it (sudo, wheel, admin). sudo only tells once given a password,
	// so the UI may still try, and warns first.
	Unlikely = "unlikely"
	// None: no sudo, or the user may not use it; root's commands go to a
	// terminal.
	None = "none"
)

// Keeper holds each server's sudo password for the session.
type Keeper struct {
	run Runner
	// stream, when set, starts a command that keeps running (UseStream).
	stream Streamer
	mu     sync.Mutex
	pw     map[string][]byte
	// who caches each server's user: root, and in an admin group.
	who map[string]user
	// idle is how long an unused password is kept, as sudo's own
	// timestamp_timeout does; 0 keeps it for the whole session. Each
	// server's timer restarts whenever its password is used, and gen
	// tells a timer that fires late from the current one.
	idle   time.Duration
	timers map[string]*time.Timer
	gen    map[string]uint64
}

// DefaultForgetAfter is how long an unused password is kept until the
// user picks otherwise: sudo's own default.
const DefaultForgetAfter = 15 * time.Minute

type user struct {
	root, admin bool
}

// New creates a keeper that runs through run.
func New(run Runner) *Keeper {
	return &Keeper{
		run: run, pw: map[string][]byte{}, who: map[string]user{},
		idle: DefaultForgetAfter, timers: map[string]*time.Timer{}, gen: map[string]uint64{},
	}
}

// SetForgetAfter sets how long a password nobody uses is kept; 0 keeps
// it until the session ends. The passwords kept now count from now.
func (k *Keeper) SetForgetAfter(d time.Duration) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.idle = max(d, 0)
	for id := range k.pw {
		k.touch(id)
	}
}

// touch restarts the server's timer; k.mu is held.
func (k *Keeper) touch(serverID string) {
	k.stop(serverID)
	if k.idle == 0 {
		return
	}
	k.gen[serverID]++
	g := k.gen[serverID]
	k.timers[serverID] = time.AfterFunc(k.idle, func() { k.expire(serverID, g) })
}

// stop drops the server's timer, and any that already fired; k.mu is held.
func (k *Keeper) stop(serverID string) {
	if t, ok := k.timers[serverID]; ok {
		t.Stop()
		delete(k.timers, serverID)
	}
	k.gen[serverID]++
}

// expire wipes the password once its timer fires, unless it was used or
// set again since.
func (k *Keeper) expire(serverID string, g uint64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.gen[serverID] != g {
		return
	}
	delete(k.timers, serverID)
	if p, ok := k.pw[serverID]; ok {
		wipe(p)
		delete(k.pw, serverID)
	}
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// Forget wipes the server's password.
func (k *Keeper) Forget(serverID string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.stop(serverID)
	if p, ok := k.pw[serverID]; ok {
		wipe(p)
		delete(k.pw, serverID)
	}
	delete(k.who, serverID)
}

// ForgetAll wipes every password.
func (k *Keeper) ForgetAll() {
	k.mu.Lock()
	defer k.mu.Unlock()
	for id, p := range k.pw {
		k.stop(id)
		wipe(p)
		delete(k.pw, id)
	}
	k.who = map[string]user{}
}

// Observe forgets passwords on the events that end a session: a server
// that is no longer connected, and the app locking. The app passes every
// event it emits.
func (k *Keeper) Observe(name string, payload any) {
	switch name {
	case events.ConnStatus:
		if st, ok := payload.(conn.Status); ok && st.State != conn.StateConnected {
			k.Forget(st.ServerID)
		}
	case events.LockState:
		if st, ok := payload.(lock.State); ok && st.Locked {
			k.ForgetAll()
		}
	}
}

// has tells whether a password is kept, without counting as a use.
func (k *Keeper) has(serverID string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	_, ok := k.pw[serverID]
	return ok
}

// password is a copy of the server's password, for one use: it restarts
// the timer that forgets it.
func (k *Keeper) password(serverID string) []byte {
	k.mu.Lock()
	defer k.mu.Unlock()
	p, ok := k.pw[serverID]
	if !ok {
		return nil
	}
	// Being used keeps it: the timer starts over.
	k.touch(serverID)
	return append([]byte(nil), p...)
}

// adminGroups are the groups distributions give sudo to.
var adminGroups = map[string]bool{"sudo": true, "wheel": true, "admin": true}

// whoami tells whether the server's user is root and in an admin group,
// asking once.
func (k *Keeper) whoami(ctx context.Context, serverID, app string) (user, error) {
	k.mu.Lock()
	u, ok := k.who[serverID]
	k.mu.Unlock()
	if ok {
		return u, nil
	}
	res, err := k.run.RunInput(ctx, serverID, app, "id -u; id -Gn", nil)
	if err != nil {
		return user{}, err
	}
	uid, groups, _ := strings.Cut(string(res.Stdout), "\n")
	u.root = strings.TrimSpace(uid) == "0"
	for _, g := range strings.Fields(groups) {
		u.admin = u.admin || adminGroups[g]
	}
	k.mu.Lock()
	k.who[serverID] = u
	k.mu.Unlock()
	return u, nil
}

// Lines that run line through sudo: without a password, and with the
// password as the first line of stdin. -k makes sudo read the password
// every time, so it never reaches the command's stdin when sudo still
// remembers an earlier one; -p ” keeps the prompt out of the output.
//
// sudo runs under the C locale: Davish reads its messages, which a German
// or French server would otherwise translate.
func sudoLine(args ...string) string {
	return "LC_ALL=C " + shellx.Cmd("sudo", args...).String()
}

func noPasswordLine(line string) string {
	return sudoLine("-n", "--", "sh", "-c", line)
}

func passwordLine(line string) string {
	return sudoLine("-S", "-k", "-p", "", "--", "sh", "-c", line)
}

// withPassword is pw's line then stdin, in a buffer of its own so wiping
// it touches nothing else.
func withPassword(pw, stdin []byte) []byte {
	in := make([]byte, 0, len(pw)+1+len(stdin))
	in = append(in, pw...)
	in = append(in, '\n')
	return append(in, stdin...)
}

func needsPassword(stderr []byte) bool {
	return bytes.Contains(stderr, []byte("sudo: a password is required"))
}

func noSudo(res audit.Result) bool {
	e := string(res.Stderr)
	return (res.Exit == 127 && strings.Contains(e, "sudo")) ||
		strings.Contains(e, "is not in the sudoers file") ||
		strings.Contains(e, "may not run sudo") ||
		strings.Contains(e, "is not allowed to execute") ||
		// requiretty, the default on older CentOS and RHEL: sudo only
		// runs from a terminal, so the command goes to one.
		strings.Contains(e, "must have a tty")
}

func wrongPassword(stderr []byte) bool {
	return bytes.Contains(stderr, []byte("incorrect password attempt"))
}

// Run runs line as root on the server: as it is when the user is root,
// else through sudo, without a password when sudo allows, else with the
// session's password. A non-zero exit of line itself is in Result, as
// audit.Runner does.
//
// Errors: SUDO_PASSWORD_REQUIRED when sudo asks and Davish has no password
// yet (the UI asks, then calls Run again); SUDO_PASSWORD_WRONG when the
// password no longer works (it is forgotten); CMD_NEEDS_ROOT when the user
// cannot use sudo at all (the UI offers a terminal).
func (k *Keeper) Run(ctx context.Context, serverID, app, line string, stdin []byte) (audit.Result, error) {
	return k.runAs(ctx, serverID, app, line, noPasswordLine(line), passwordLine(line), stdin)
}

// RunArgs runs one command, args, as root: sudo runs it as it is, not
// through sh -c, so a sudoers rule naming that very command (the Users
// app's, ADR 0057) matches it. Passwords are handled as in Run.
func (k *Keeper) RunArgs(ctx context.Context, serverID, app string, args []string, stdin []byte) (audit.Result, error) {
	plain := shellx.Cmd(args[0], args[1:]...).String()
	noPw := sudoLine(append([]string{"-n", "--"}, args...)...)
	withPw := sudoLine(append([]string{"-S", "-k", "-p", "", "--"}, args...)...)
	return k.runAs(ctx, serverID, app, plain, noPw, withPw, stdin)
}

// runAs is Run with the three forms of the command: as it is for a root
// login, through sudo without a password, and with one on stdin.
func (k *Keeper) runAs(ctx context.Context, serverID, app, line, noPw, pwLine string, stdin []byte) (audit.Result, error) {
	u, err := k.whoami(ctx, serverID, app)
	if err != nil {
		return audit.Result{}, err
	}
	if u.root {
		return k.run.RunInput(ctx, serverID, app, line, stdin)
	}
	res, err := k.run.RunInput(ctx, serverID, app, noPw, stdin)
	if err != nil {
		return res, err
	}
	switch {
	case noSudo(res):
		return res, apperr.New(apperr.CmdNeedsRoot, "this user cannot use sudo")
	case !needsPassword(res.Stderr):
		return res, nil
	}
	// The command's own stderr may say the same words, after it ran as
	// root; only sudo itself, asked without the command, is believed.
	if probe, perr := k.run.RunInput(ctx, serverID, app, sudoLine("-n", "true"), nil); perr != nil {
		return res, perr
	} else if probe.Exit == 0 {
		return res, nil
	}
	pw := k.password(serverID)
	if pw == nil {
		return res, apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password")
	}
	in := withPassword(pw, stdin)
	defer wipe(in)
	wipe(pw)
	if len(stdin) == 0 {
		ctx = audit.PasswordStdin(ctx)
	}
	res, err = k.run.RunInput(ctx, serverID, app, pwLine, in)
	if err != nil {
		return res, err
	}
	if wrongPassword(res.Stderr) {
		k.Forget(serverID)
		return res, apperr.New(apperr.SudoPasswordWrong, "sudo did not accept the password")
	}
	return res, nil
}

// Prepare gives line as it runs as root for a command that cannot go
// through Run because it keeps running, such as a followed log: the line
// to start, and what to write on its stdin first. That is the password
// line when sudo needs it, nil otherwise; the caller writes it once and
// wipes it. Errors are Run's, without starting anything.
//
// When sudo turns the password down, the command's stderr says so (see
// RefusedPassword), and the caller forgets it with Forget.
func (k *Keeper) Prepare(ctx context.Context, serverID, app, line string) (string, []byte, error) {
	u, err := k.whoami(ctx, serverID, app)
	if err != nil {
		return "", nil, err
	}
	if u.root {
		return line, nil, nil
	}
	res, err := k.run.RunInput(ctx, serverID, app, sudoLine("-n", "true"), nil)
	if err != nil {
		return "", nil, err
	}
	switch {
	case res.Exit == 0:
		return noPasswordLine(line), nil, nil
	case noSudo(res):
		return "", nil, apperr.New(apperr.CmdNeedsRoot, "this user cannot use sudo")
	}
	pw := k.password(serverID)
	if pw == nil {
		return "", nil, apperr.New(apperr.SudoPasswordRequired, "sudo asks for a password")
	}
	defer wipe(pw)
	return passwordLine(line), withPassword(pw, nil), nil
}

// RefusedPassword tells whether a stderr line is sudo turning down the
// password a Prepare'd command was given.
func RefusedPassword(line string) bool {
	return wrongPassword([]byte(line))
}

// UseStream lets a command that keeps running be started through s, so its
// output arrives while it runs (Packages). Without it, Prepare and RunInput
// remain the way, and Stream says the host cannot keep a command running.
func (k *Keeper) UseStream(s Streamer) { k.stream = s }

// Stream runs line as root on a server and hands its output back as it comes,
// for a change that runs for minutes and whose progress the user watches. The
// password rules are Prepare's, decided before anything starts: as it is for a
// root login, through sudo without a password when sudo allows, else with the
// session's one written once on stdin and wiped when the command ends.
//
// Errors: SUDO_PASSWORD_REQUIRED when sudo asks and Davish has no password yet
// (the UI asks, then calls again); CMD_NEEDS_ROOT when the user cannot use sudo
// at all. A password sudo turns down is not an error here — it is in the
// command's error output, and RefusedPassword says so once the stream ended,
// as it does for a followed log.
func (k *Keeper) Stream(ctx context.Context, serverID, app, line string, stdin []byte) (*audit.Stream, error) {
	if k.stream == nil {
		return nil, apperr.New(apperr.CmdFailed, "this host cannot keep a command running")
	}
	asRoot, in, err := k.Prepare(ctx, serverID, app, line)
	if err != nil {
		return nil, err
	}
	if len(in) > 0 {
		// The password line, then whatever the caller had to say. Wiped when
		// the command ends: sudo reads it while the command runs.
		if len(stdin) > 0 {
			in = append(in, stdin...)
		}
	} else {
		in = stdin
	}
	st, err := k.stream.Stream(ctx, serverID, app, asRoot, in)
	if err != nil {
		wipe(in)
		return nil, err
	}
	if len(in) > 0 {
		st.AfterEnd(func(int, error) { wipe(in) })
	}
	return st, nil
}

// State tells how the server's user reaches root, asking sudo without a
// password; it never prompts.
func (k *Keeper) State(ctx context.Context, serverID string) (string, error) {
	u, err := k.whoami(ctx, serverID, "sudo")
	if err != nil {
		return "", err
	}
	if u.root {
		return Root, nil
	}
	res, err := k.run.RunInput(ctx, serverID, "sudo", sudoLine("-n", "true"), nil)
	if err != nil {
		return "", err
	}
	switch {
	case res.Exit == 0:
		return NoPassword, nil
	case noSudo(res):
		return None, nil
	case k.has(serverID):
		return Ready, nil
	case !u.admin:
		return Unlikely, nil
	}
	return Password, nil
}

// SetPassword checks pw with sudo -v and keeps it for the session only
// when sudo accepts it.
func (k *Keeper) SetPassword(ctx context.Context, serverID string, pw []byte) error {
	if len(pw) == 0 || bytes.ContainsAny(pw, "\n\r") {
		return apperr.New(apperr.InvalidInput, "not a password")
	}
	in := withPassword(pw, nil)
	defer wipe(in)
	res, err := k.run.RunInput(audit.PasswordStdin(ctx), serverID, "sudo", sudoLine("-S", "-k", "-p", "", "-v"), in)
	if err != nil {
		return err
	}
	switch {
	case noSudo(res):
		return apperr.New(apperr.CmdNeedsRoot, "this user cannot use sudo")
	case res.Exit != 0:
		return apperr.New(apperr.SudoPasswordWrong, "sudo did not accept the password")
	}
	k.mu.Lock()
	if old, ok := k.pw[serverID]; ok {
		wipe(old)
	}
	k.pw[serverID] = append([]byte(nil), pw...)
	k.touch(serverID)
	k.mu.Unlock()
	return nil
}
