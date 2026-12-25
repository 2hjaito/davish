package nginx

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/audit"
	"davish/internal/shellx"
)

// web is how Davish tests and reloads Apache or Caddy (#278), and where
// Apache on Debian turns sites on and off.
type web struct {
	name string
	test shellx.Command
	unit string
	// valid is what the test prints when the config is valid, to tell a
	// failed test from a failed reload.
	valid string
	parse func(out string, exit int) TestResult
	// available and enabled are the folders of sites turned on by a link;
	// empty when the layout has none.
	available, enabled string
}

var (
	apacheDebianWeb = web{
		name: "Apache", test: shellx.Cmd("apache2ctl", "-t"), unit: "apache2", valid: "Syntax OK",
		parse: parseApacheTest, available: ApacheAvailable, enabled: ApacheEnabled,
	}
	apacheRHELWeb = web{
		name: "Apache", test: shellx.Cmd("apachectl", "-t"), unit: "httpd", valid: "Syntax OK",
		parse: parseApacheTest,
	}
	caddyWeb = web{
		name: "Caddy", test: shellx.Cmd("caddy", "validate", "--config", Caddyfile, "--adapter", "caddyfile"),
		unit: "caddy", valid: "Valid configuration", parse: parseCaddyTest,
	}
)

// webOf finds how the server runs kind: Apache or Caddy.
func webOf(sc *sftp.Client, kind string) (web, error) {
	switch {
	case kind == WebApache && exists(sc, ApacheDebian):
		return apacheDebianWeb, nil
	case kind == WebApache && exists(sc, ApacheRHEL):
		return apacheRHELWeb, nil
	case kind == WebCaddy && exists(sc, Caddyfile):
		return caddyWeb, nil
	case kind == WebApache || kind == WebCaddy:
		return web{}, apperr.New(apperr.CmdMissing, kind+" is not installed on the server")
	}
	return web{}, apperr.New(apperr.InvalidInput, "not a web server Davish knows")
}

func (s *Service) webFor(serverID, kind string) (web, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return web{}, err
	}
	return webOf(sc, kind)
}

// reloadLine is exactly what reloading w runs: the reload only happens if
// the test passes.
func (w web) reloadLine() string {
	return w.test.String() + " && " + shellx.Cmd("systemctl", "reload", w.unit).String()
}

func (w web) reloadSudo() string {
	return shellx.Cmd("sudo", w.test.Args()...).String() + " && " + shellx.Cmd("sudo", "systemctl", "reload", w.unit).String()
}

// WebPlanToggle is PlanToggle for Apache on Debian and Ubuntu, whose
// sites-enabled holds links as nginx's does. Other layouts have nothing
// to turn on or off.
func (s *Service) WebPlanToggle(ctx context.Context, serverID, kind, name string, enable bool) (TogglePlan, error) {
	if kind == WebNginx {
		return s.PlanToggle(ctx, serverID, name, enable)
	}
	w, err := s.webFor(serverID, kind)
	if err != nil {
		return TogglePlan{}, err
	}
	if w.available == "" {
		return TogglePlan{}, apperr.New(apperr.InvalidInput, w.name+" has no sites-enabled here")
	}
	return s.planToggleIn(serverID, w.available, w.enabled, name, enable)
}

// WebToggle runs command, which must be the one WebPlanToggle gives now.
func (s *Service) WebToggle(ctx context.Context, serverID, kind, name string, enable bool, command string) error {
	plan, err := s.WebPlanToggle(ctx, serverID, kind, name, enable)
	if err != nil {
		return err
	}
	return s.runToggle(ctx, serverID, plan, command)
}

// WebTest tests the config of Apache or Caddy.
func (s *Service) WebTest(ctx context.Context, serverID, kind string) (TestResult, error) {
	w, err := s.webFor(serverID, kind)
	if err != nil {
		return TestResult{}, err
	}
	res, err := s.run.Run(ctx, serverID, app, w.test)
	if err != nil {
		return TestResult{}, err
	}
	if res.Exit == 127 {
		return TestResult{}, apperr.New(apperr.CmdMissing, w.name+" is not installed on the server")
	}
	t := w.parse(output(res), res.Exit)
	if !t.NeedsRoot {
		return t, nil
	}
	if res, ok, err := s.asRoot(ctx, serverID, w.test.String()); err != nil {
		return t, err
	} else if ok {
		return w.parse(output(res), res.Exit), nil
	}
	return t, nil
}

// WebReloadCommand is exactly what WebReload runs for kind on the server.
func (s *Service) WebReloadCommand(_ context.Context, serverID, kind string) (string, error) {
	w, err := s.webFor(serverID, kind)
	if err != nil {
		return "", err
	}
	return w.reloadLine(), nil
}

// WebReload tests the config and, if it passes, reloads the server.
// command must be what WebReloadCommand gives now.
func (s *Service) WebReload(ctx context.Context, serverID, kind, command string) (ReloadResult, error) {
	w, err := s.webFor(serverID, kind)
	if err != nil {
		return ReloadResult{}, err
	}
	if w.reloadLine() != command {
		return ReloadResult{}, apperr.New(apperr.FSStale, "the server changed since the reload was confirmed")
	}
	res, err := s.run.RunLine(ctx, serverID, app, command)
	if err != nil {
		return ReloadResult{}, err
	}
	r, err := w.readReload(res)
	if err != nil || !r.NeedsRoot {
		return r, err
	}
	if res, ok, err := s.asRoot(ctx, serverID, command); err != nil {
		return r, err
	} else if ok {
		return w.readReload(res)
	}
	return r, nil
}

func (w web) readReload(res audit.Result) (ReloadResult, error) {
	out := output(res)
	r := ReloadResult{Sudo: w.reloadSudo()}
	switch {
	case res.Exit == 0:
		r.Test = w.parse(out, 0)
		r.Reloaded = true
		return r, nil
	case res.Exit == 127:
		return ReloadResult{}, apperr.New(apperr.CmdMissing, w.name+" is not installed on the server")
	case strings.Contains(out, w.valid):
		// The test passed; systemctl refused or failed.
		r.Test = w.parse(out, 0)
		if strings.Contains(out, "Interactive authentication required") || strings.Contains(out, "Access denied") {
			r.NeedsRoot = true
			return r, nil
		}
		return r, apperr.New(apperr.CmdFailed, w.name+" did not reload")
	}
	r.Test = w.parse(out, res.Exit)
	r.NeedsRoot = r.Test.NeedsRoot
	return r, nil
}

// output is what a test printed: Apache writes to stderr, Caddy logs to
// stderr and says the config is valid on stdout.
func output(res audit.Result) string {
	return strings.TrimSpace(string(res.Stderr) + "\n" + string(res.Stdout))
}

var apacheSyntax = regexp.MustCompile(`Syntax error on line (\d+) of (.+?):\s*$`)

// parseApacheTest reads apachectl -t: "Syntax error on line N of FILE:"
// followed by the message, or one-line AHnnnnn messages.
func parseApacheTest(out string, exit int) TestResult {
	r := TestResult{OK: exit == 0, Issues: []Issue{}, Output: out}
	lines := strings.Split(out, "\n")
	errs, denied := 0, 0
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || line == "Syntax OK" || strings.HasPrefix(line, "Action '") {
			continue
		}
		is := Issue{Level: "error", Message: line}
		if m := apacheSyntax.FindStringSubmatch(line); m != nil {
			is.File = m[2]
			is.Line, _ = strconv.Atoi(m[1])
			is.Message = ""
			if i+1 < len(lines) {
				is.Message = strings.TrimSpace(lines[i+1])
				i++
			}
		} else if r.OK || strings.Contains(line, "AH00558") {
			// The server name guess prints even when all is well.
			is.Level = "warn"
		}
		r.Issues = append(r.Issues, is)
		if is.Level == "error" {
			errs++
			if strings.Contains(is.Message, "Permission denied") {
				denied++
			}
		}
	}
	r.NeedsRoot = !r.OK && errs > 0 && errs == denied
	return r
}

var caddyAt = regexp.MustCompile(`(/\S+?):(\d+)\b`)

// parseCaddyTest reads caddy validate: on failure an "Error: …" line,
// often naming the file and line of the Caddyfile.
func parseCaddyTest(out string, exit int) TestResult {
	r := TestResult{OK: exit == 0, Issues: []Issue{}, Output: out}
	if r.OK {
		return r
	}
	for line := range strings.Lines(out) {
		msg, ok := strings.CutPrefix(strings.TrimSpace(line), "Error: ")
		if !ok {
			continue
		}
		is := Issue{Level: "error", Message: msg}
		if m := caddyAt.FindStringSubmatch(msg); m != nil {
			is.File = m[1]
			is.Line, _ = strconv.Atoi(m[2])
		}
		r.Issues = append(r.Issues, is)
	}
	low := strings.ToLower(out)
	r.NeedsRoot = strings.Contains(low, "permission denied")
	return r
}
