// Package notify sets up davish-notify on a server (ADR 0056): a small sh
// script that sends a message to Telegram, Zalo Bot, Discord, ntfy or a
// webhook, for cron jobs and deploys to call. Davish writes the script and
// one file per channel over SFTP, sends a test message, and removes what it
// wrote; nothing runs on the server between calls.
package notify

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

//go:embed davish-notify.sh
var script []byte

// ScriptVersion is the version line of the embedded script; a server with
// an older one is offered the update.
const ScriptVersion = 2

const versionMark = "# davish-notify-version: "

// Paths under the login user's home.
const (
	scriptRel   = ".local/bin/davish-notify"
	configRel   = ".config/davish-notify"
	channelsRel = ".config/davish-notify/channels"
)

// Kinds of channel.
const (
	Telegram = "telegram"
	Zalo     = "zalo"
	Discord  = "discord"
	WeCom    = "wecom"
	Ntfy     = "ntfy"
	Webhook  = "webhook"
)

// field is one setting of a kind of channel.
type field struct {
	key      string
	required bool
	secret   bool
	valid    *regexp.Regexp
}

var (
	botToken = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
	chatID   = regexp.MustCompile(`^-?[A-Za-z0-9_.@-]{1,64}$`)
	httpsURL = regexp.MustCompile(`^https?://[^\s"'\\]+$`)
	bearer   = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]{1,512}$`)
	header   = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}: [^"\\\r\n]{1,512}$`)
	nameRe   = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
)

var kinds = map[string][]field{
	Telegram: {{key: "TOKEN", required: true, secret: true, valid: botToken}, {key: "CHAT_ID", required: true, valid: chatID}},
	Zalo:     {{key: "TOKEN", required: true, secret: true, valid: botToken}, {key: "CHAT_ID", required: true, valid: chatID}},
	Discord:  {{key: "URL", required: true, secret: true, valid: httpsURL}},
	WeCom:    {{key: "URL", required: true, secret: true, valid: httpsURL}},
	Ntfy:     {{key: "URL", required: true, secret: true, valid: httpsURL}, {key: "TOKEN", secret: true, valid: bearer}},
	Webhook:  {{key: "URL", required: true, secret: true, valid: httpsURL}, {key: "HEADER", secret: true, valid: header}},
}

// Channel is one place messages go.
type Channel struct {
	Name   string            `json:"name"`
	Kind   string            `json:"kind"`
	Fields map[string]string `json:"fields"`
}

// Validate checks the name, the kind and every field, so that nothing that
// could break the file or the script's curl config is written.
func (c Channel) Validate() error {
	if !nameRe.MatchString(c.Name) || c.Name == "all" {
		return apperr.New(apperr.InvalidInput, "a channel name is 1 to 32 of a-z, 0-9, _ and -, and not \"all\"")
	}
	fs, ok := kinds[c.Kind]
	if !ok {
		return apperr.New(apperr.InvalidInput, "unknown kind of channel")
	}
	known := map[string]bool{}
	for _, f := range fs {
		known[f.key] = true
		v := c.Fields[f.key]
		if v == "" {
			if f.required {
				return apperr.New(apperr.InvalidInput, f.key+" is required")
			}
			continue
		}
		if !f.valid.MatchString(v) {
			return apperr.New(apperr.InvalidInput, f.key+" is not in the expected form")
		}
	}
	for k := range c.Fields {
		if !known[k] && c.Fields[k] != "" {
			return apperr.New(apperr.InvalidInput, "unknown field "+k)
		}
	}
	return nil
}

// conf is the channel's file: KIND first, then its fields in a fixed order.
func (c Channel) conf() []byte {
	var b strings.Builder
	b.WriteString("# Written by Davish (Notify app). Readable by its owner only.\n")
	b.WriteString("KIND=" + c.Kind + "\n")
	for _, f := range kinds[c.Kind] {
		if v := c.Fields[f.key]; v != "" {
			b.WriteString(f.key + "=" + v + "\n")
		}
	}
	return []byte(b.String())
}

// parseConf reads a channel file back the way the script does.
func parseConf(name string, b []byte) Channel {
	c := Channel{Name: name, Fields: map[string]string{}}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		if k == "KIND" {
			c.Kind = v
		} else {
			c.Fields[k] = v
		}
	}
	return c
}

// Masked hides the secret fields: the first and last few characters stay so
// the user can tell two tokens apart.
func (c Channel) Masked() Channel {
	out := Channel{Name: c.Name, Kind: c.Kind, Fields: map[string]string{}}
	secret := map[string]bool{}
	for _, f := range kinds[c.Kind] {
		secret[f.key] = f.secret
	}
	for k, v := range c.Fields {
		if secret[k] {
			v = mask(v)
		}
		out.Fields[k] = v
	}
	return out
}

func mask(v string) string {
	r := []rune(v)
	if len(r) <= 8 {
		return strings.Repeat("•", len(r))
	}
	return string(r[:4]) + "…" + string(r[len(r)-4:])
}

// Conns hands out a server's SFTP client.
type Conns interface {
	SFTP(serverID string) (*sftp.Client, error)
}

// Runner runs a shellx-built command line on a server and records it in
// the audit log.
type Runner interface {
	RunLine(ctx context.Context, serverID, app, line string) (audit.Result, error)
}

// Service sets up davish-notify on servers.
type Service struct {
	conns Conns
	run   Runner
}

// New creates the service.
func New(conns Conns, run Runner) *Service { return &Service{conns: conns, run: run} }

// Status is what a server has.
type Status struct {
	// Script is the script's path on the server.
	Script string `json:"script"`
	// Installed tells that the script is there; Version is its version, 0
	// for a file Davish did not write.
	Installed bool `json:"installed"`
	Version   int  `json:"version"`
	// Current tells that it is the version this Davish carries.
	Current  bool      `json:"current"`
	Channels []Channel `json:"channels"`
}

type paths struct{ home, script, config, channels string }

func (s *Service) paths(sc *sftp.Client) (paths, error) {
	home, err := sc.Getwd()
	if err != nil || !strings.HasPrefix(home, "/") {
		return paths{}, ioErr("cannot find the home folder", err)
	}
	return paths{
		home:     home,
		script:   path.Join(home, scriptRel),
		config:   path.Join(home, configRel),
		channels: path.Join(home, channelsRel),
	}, nil
}

// Status reads the script's version and the channels, secrets masked.
func (s *Service) Status(_ context.Context, serverID string) (Status, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return Status{}, err
	}
	p, err := s.paths(sc)
	if err != nil {
		return Status{}, err
	}
	st := Status{Script: p.script, Channels: []Channel{}}
	if b, ok, err := readRegular(sc, p.script, 1<<16); err != nil {
		return Status{}, err
	} else if ok {
		st.Installed = true
		st.Version = versionOf(b)
		st.Current = st.Version == ScriptVersion
	}
	names, err := channelFiles(sc, p.channels)
	if err != nil {
		return Status{}, err
	}
	for _, n := range names {
		b, ok, err := readRegular(sc, path.Join(p.channels, n+".conf"), 1<<14)
		if err != nil || !ok {
			continue
		}
		st.Channels = append(st.Channels, parseConf(n, b).Masked())
	}
	return st, nil
}

func versionOf(script []byte) int {
	for _, line := range strings.SplitN(string(script), "\n", 40) {
		if v, ok := strings.CutPrefix(line, versionMark); ok {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err == nil {
				return n
			}
		}
	}
	return 0
}

// channelFiles lists the names of the regular *.conf files in dir, sorted;
// a missing dir has none.
func channelFiles(sc *sftp.Client, dir string) ([]string, error) {
	entries, err := sc.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, ioErr("cannot list the channels", err)
	}
	var out []string
	for _, e := range entries {
		n, ok := strings.CutSuffix(e.Name(), ".conf")
		if ok && e.Mode().IsRegular() && nameRe.MatchString(n) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}

// readRegular reads p if it is a regular file (not a link) of at most max
// bytes; ok is false when there is nothing there.
func readRegular(sc *sftp.Client, p string, maxBytes int64) ([]byte, bool, error) {
	fi, err := sc.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, ioErr("cannot read "+p, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, false, apperr.New(apperr.InvalidInput, p+" is not a regular file; Davish leaves it alone")
	}
	f, err := sc.Open(p)
	if err != nil {
		return nil, false, ioErr("cannot read "+p, err)
	}
	defer f.Close() //nolint:errcheck // read only
	b, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return nil, false, ioErr("cannot read "+p, err)
	}
	return b, true, nil
}

// SaveChannel writes the channel's file, and the script when it is missing
// or older. An existing channel of that name is replaced only with replace;
// without it the error says it exists, for the UI to ask first.
func (s *Service) SaveChannel(ctx context.Context, serverID string, c Channel, replace bool) error {
	if err := c.Validate(); err != nil {
		return err
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return err
	}
	p, err := s.paths(sc)
	if err != nil {
		return err
	}
	if err := s.installScript(sc, p); err != nil {
		return err
	}
	for _, d := range []string{p.config, p.channels} {
		if err := mkdirPrivate(sc, d); err != nil {
			return err
		}
	}
	file := path.Join(p.channels, c.Name+".conf")
	if fi, err := sc.Lstat(file); err == nil {
		if !fi.Mode().IsRegular() {
			return apperr.New(apperr.InvalidInput, file+" is not a regular file; Davish leaves it alone")
		}
		if !replace {
			return apperr.New(apperr.FSExists, "a channel named "+c.Name+" exists")
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeAtomic(sc, file, c.conf(), 0o600)
}

// installScript writes the script when it is missing or an older version
// Davish wrote; a file of the same name Davish did not write is refused.
func (s *Service) installScript(sc *sftp.Client, p paths) error {
	b, ok, err := readRegular(sc, p.script, 1<<16)
	if err != nil {
		return err
	}
	if ok {
		v := versionOf(b)
		if v == 0 {
			return apperr.New(apperr.FSExists, p.script+" exists and Davish did not write it")
		}
		if v >= ScriptVersion {
			return nil
		}
	}
	if err := sc.MkdirAll(path.Dir(p.script)); err != nil {
		return ioErr("cannot make "+path.Dir(p.script), err)
	}
	return writeAtomic(sc, p.script, script, 0o700)
}

// mkdirPrivate makes d for its owner only; an existing d must be a folder,
// and is narrowed to 0700.
func mkdirPrivate(sc *sftp.Client, d string) error {
	fi, err := sc.Lstat(d)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := sc.MkdirAll(d); err != nil {
			return ioErr("cannot make "+d, err)
		}
	case err != nil:
		return ioErr("cannot read "+d, err)
	case !fi.IsDir():
		return apperr.New(apperr.InvalidInput, d+" is not a folder; Davish leaves it alone")
	}
	if err := sc.Chmod(d, 0o700); err != nil {
		return ioErr("cannot make "+d+" private", err)
	}
	return nil
}

// writeAtomic writes data to a part file made with O_EXCL beside p, sets
// its mode before any byte is written, then renames it over p.
func writeAtomic(sc *sftp.Client, p string, data []byte, mode os.FileMode) error {
	var r [6]byte
	if _, err := rand.Read(r[:]); err != nil {
		return apperr.Wrap(apperr.Internal, "cannot name the part file", err)
	}
	tmp := path.Join(path.Dir(p), "."+path.Base(p)+".davish-part-"+hex.EncodeToString(r[:]))
	f, err := sc.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return ioErr("cannot write "+p, err)
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()      //nolint:errcheck,gosec // failed anyway
			sc.Remove(tmp) //nolint:errcheck,gosec // our own part file
		}
	}()
	if err := f.Chmod(mode); err != nil {
		return ioErr("cannot set the mode of "+p, err)
	}
	if _, err := f.Write(data); err != nil {
		return ioErr("cannot write "+p, err)
	}
	if err := f.Close(); err != nil {
		return ioErr("cannot write "+p, err)
	}
	if err := sc.PosixRename(tmp, p); err != nil {
		return ioErr("cannot write "+p, err)
	}
	ok = true
	return nil
}

// CopyResult is how copying one channel to one server went.
type CopyResult struct {
	Server string `json:"server"`
	Name   string `json:"name"`
	// Error is empty when it was written; FS_EXISTS means a channel of that
	// name is there and replace was not given.
	Error string `json:"error,omitempty"`
	Code  string `json:"code,omitempty"`
}

// CopyChannels sets up the named channels of server from on every server
// in to: the script, and each channel's file read from the source. The
// values pass through memory only, and are checked as a new channel is.
// A channel of the same name on a target is replaced only with replace.
func (s *Service) CopyChannels(ctx context.Context, from string, names, to []string, replace bool) ([]CopyResult, error) {
	sc, err := s.conns.SFTP(from)
	if err != nil {
		return nil, err
	}
	p, err := s.paths(sc)
	if err != nil {
		return nil, err
	}
	chans := make([]Channel, 0, len(names))
	for _, n := range names {
		if !nameRe.MatchString(n) {
			return nil, apperr.New(apperr.InvalidInput, "not a channel name")
		}
		b, ok, err := readRegular(sc, path.Join(p.channels, n+".conf"), 1<<14)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, apperr.New(apperr.InvalidInput, "no channel named "+n)
		}
		c := parseConf(n, b)
		if err := c.Validate(); err != nil {
			return nil, err
		}
		chans = append(chans, c)
	}
	var out []CopyResult
	for _, srv := range to {
		if srv == from {
			continue
		}
		for _, c := range chans {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			r := CopyResult{Server: srv, Name: c.Name}
			if err := s.SaveChannel(ctx, srv, c, replace); err != nil {
				r.Error = err.Error()
				var ae *apperr.Error
				if errors.As(err, &ae) {
					r.Code = string(ae.Code)
				}
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// RemoveChannel deletes one channel's file, only if it is a regular file.
func (s *Service) RemoveChannel(_ context.Context, serverID, name string) error {
	if !nameRe.MatchString(name) {
		return apperr.New(apperr.InvalidInput, "not a channel name")
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return err
	}
	p, err := s.paths(sc)
	if err != nil {
		return err
	}
	return removeRegular(sc, path.Join(p.channels, name+".conf"))
}

func removeRegular(sc *sftp.Client, p string) error {
	fi, err := sc.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ioErr("cannot read "+p, err)
	}
	if !fi.Mode().IsRegular() {
		return apperr.New(apperr.InvalidInput, p+" is not a regular file; Davish leaves it alone")
	}
	if err := sc.Remove(p); err != nil {
		return ioErr("cannot remove "+p, err)
	}
	return nil
}

// Plan is what removing davish-notify deletes, listed before it runs.
type Plan struct {
	// Files are removed one by one by these exact paths.
	Files []string `json:"files"`
	// Folders are removed only if they are empty afterwards.
	Folders []string `json:"folders"`
	// Kept are files in the channels folder that Davish did not write
	// (another name, a link): they stay, and so does the folder.
	Kept []string `json:"kept"`
}

// UninstallPlan lists what Uninstall removes. It reads only.
func (s *Service) UninstallPlan(_ context.Context, serverID string) (Plan, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return Plan{}, err
	}
	p, err := s.paths(sc)
	if err != nil {
		return Plan{}, err
	}
	return plan(sc, p)
}

func plan(sc *sftp.Client, p paths) (Plan, error) {
	out := Plan{Files: []string{}, Folders: []string{}, Kept: []string{}}
	if b, ok, err := readRegular(sc, p.script, 1<<16); err == nil && ok && versionOf(b) > 0 {
		out.Files = append(out.Files, p.script)
	}
	entries, err := sc.ReadDir(p.channels)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Plan{}, ioErr("cannot list the channels", err)
	}
	for _, e := range entries {
		full := path.Join(p.channels, e.Name())
		n, isConf := strings.CutSuffix(e.Name(), ".conf")
		if isConf && e.Mode().IsRegular() && nameRe.MatchString(n) {
			out.Files = append(out.Files, full)
		} else {
			out.Kept = append(out.Kept, full)
		}
	}
	if err == nil {
		out.Folders = append(out.Folders, p.channels, p.config)
	}
	return out, nil
}

// Uninstall removes what UninstallPlan lists, by the same rules: each file
// by its exact path if it is still a regular file, and the folders only if
// nothing else is left in them.
func (s *Service) Uninstall(ctx context.Context, serverID string) (Plan, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return Plan{}, err
	}
	p, err := s.paths(sc)
	if err != nil {
		return Plan{}, err
	}
	pl, err := plan(sc, p)
	if err != nil {
		return Plan{}, err
	}
	for _, f := range pl.Files {
		if err := ctx.Err(); err != nil {
			return pl, err
		}
		if err := removeRegular(sc, f); err != nil {
			return pl, err
		}
	}
	if len(pl.Kept) == 0 {
		for _, d := range pl.Folders {
			// RemoveDirectory fails on a folder that is not empty, which
			// is the check: anything else in it stays.
			sc.RemoveDirectory(d) //nolint:errcheck,gosec // a folder with more in it stays
		}
	}
	return pl, nil
}

// Test sends message through one channel (or "all") with the installed
// script and returns what it printed.
func (s *Service) Test(ctx context.Context, serverID, name, message string) (string, error) {
	if name != "all" && !nameRe.MatchString(name) {
		return "", apperr.New(apperr.InvalidInput, "not a channel name")
	}
	if strings.TrimSpace(message) == "" {
		return "", apperr.New(apperr.InvalidInput, "the message is empty")
	}
	line := shellx.Cmd("sh", "-c", `exec "$HOME/`+scriptRel+`" -c "$1" "$2"`, "davish-notify", name, message).String()
	res, err := s.run.RunLine(ctx, serverID, "notify", line)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(string(res.Stdout) + string(res.Stderr))
	if res.Exit != 0 {
		return out, apperr.New(apperr.CmdFailed, firstLine(out))
	}
	return out, nil
}

// ioErr maps an SFTP failure to the user's error: a refusal is a
// permission problem, anything else an internal one.
func ioErr(msg string, err error) error {
	if errors.Is(err, os.ErrPermission) {
		return apperr.Wrap(apperr.FSPermissionDenied, msg, err)
	}
	return apperr.Wrap(apperr.Internal, msg, err)
}

func firstLine(s string) string {
	if s == "" {
		return "davish-notify failed"
	}
	l, _, _ := strings.Cut(s, "\n")
	return l
}
