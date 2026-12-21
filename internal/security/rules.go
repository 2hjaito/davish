package security

import (
	"context"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Deleting one ufw rule (#325). A rule is named by the line `ufw show
// added` prints for it, such as "ufw allow 22/tcp", never by its number:
// numbers shift when another rule comes or goes between the list and the
// delete. ufw deletes a rule by its text, with its IPv6 copy, and exits 0
// even when no such rule exists, so the command checks the line is there
// before and gone after.

// maxRuleLen bounds a rule line; ufw's own are far shorter.
const maxRuleLen = 512

var (
	// ruleWord is an unquoted word of a rule: ports, ranges, addresses,
	// interfaces, protocols and keywords.
	ruleWord = regexp.MustCompile(`^[A-Za-z0-9_.:/,-]+$`)
	// ruleQuoted is a quoted word: an application profile name or a
	// comment. ufw itself refuses a comment with a quote in it.
	ruleQuoted = regexp.MustCompile(`^[A-Za-z0-9 _.()+,:/-]+$`)
)

// ufwRule is one rule from `ufw show added`.
type ufwRule struct {
	action string   // allow, deny, reject or limit
	args   []string // the rule after "ufw", without its comment
	dir    string   // in, out or ""
	iface  string   // the interface after "on", or ""
	from   string   // source address, "" for any
	to     string   // destination address, "" for any
	port   string   // destination port spec or service name, "" for every port
	app    string   // application profile, "" for none
	proto  string   // tcp, udp, …, "" for any
}

// splitRule splits a rule line into words; a single-quoted part is one
// word. quoted tells which words were quoted.
func splitRule(line string) (words []string, quoted []bool, ok bool) {
	var b strings.Builder
	in, started, wasQuoted := false, false, false
	flush := func() {
		if started {
			words = append(words, b.String())
			quoted = append(quoted, wasQuoted)
		}
		b.Reset()
		started, wasQuoted = false, false
	}
	for _, r := range line {
		switch {
		case r == '\'':
			in = !in
			started, wasQuoted = true, true
		case !in && (r == ' ' || r == '\t'):
			flush()
		default:
			b.WriteRune(r)
			started = true
		}
	}
	if in {
		return nil, nil, false
	}
	flush()
	return words, quoted, true
}

// parseRule reads one line of `ufw show added`. Route rules and anything
// it does not understand are refused: Davish never deletes a rule whose
// words it cannot vouch for.
func parseRule(line string) (ufwRule, error) {
	bad := apperr.New(apperr.InvalidInput, "not a ufw rule Davish can delete")
	if len(line) > maxRuleLen || strings.ContainsAny(line, "\n\r\x00") {
		return ufwRule{}, bad
	}
	words, quoted, ok := splitRule(strings.TrimSpace(line))
	if !ok || len(words) < 3 || words[0] != "ufw" || quoted[0] || quoted[1] {
		return ufwRule{}, bad
	}
	words, quoted = words[1:], quoted[1:]
	// A comment is the last thing ufw prints, as comment '…'. It is not
	// needed to name the rule, so it stays out of the delete.
	if n := len(words); n >= 2 && words[n-2] == "comment" && !quoted[n-2] {
		if !quoted[n-1] || !ruleQuoted.MatchString(words[n-1]) {
			return ufwRule{}, bad
		}
		words, quoted = words[:n-2], quoted[:n-2]
	}
	for i, w := range words {
		if quoted[i] && !ruleQuoted.MatchString(w) || !quoted[i] && !ruleWord.MatchString(w) {
			return ufwRule{}, bad
		}
	}
	r := ufwRule{action: words[0], args: words}
	switch r.action {
	case "allow", "deny", "reject", "limit":
	default:
		return ufwRule{}, bad // route rules and the like
	}
	rest := words[1:]
	if len(rest) > 0 && (rest[0] == "log" || rest[0] == "log-all") {
		rest = rest[1:]
	}
	if len(rest) > 0 && (rest[0] == "in" || rest[0] == "out") {
		r.dir, rest = rest[0], rest[1:]
	}
	if len(rest) >= 2 && rest[0] == "on" {
		r.iface, rest = rest[1], rest[2:]
	}
	if len(rest) == 1 && !ruleKeywords[rest[0]] {
		// The short form: a port spec or an application profile.
		if quoted[len(words)-1] {
			r.app = rest[0]
		} else {
			r.port = rest[0]
		}
		return r, nil
	}
	last := ""
	for i := 0; i < len(rest); i++ {
		if i+1 >= len(rest) {
			return ufwRule{}, bad
		}
		v := rest[i+1]
		switch rest[i] {
		case "from":
			r.from, last = anyAddr(v), "from"
		case "to":
			r.to, last = anyAddr(v), "to"
		case "port":
			if last == "to" {
				r.port = v
			}
		case "app":
			if last == "to" {
				r.app = v
			}
		case "proto":
			r.proto = v
		default:
			return ufwRule{}, bad
		}
		i++
	}
	return r, nil
}

// ruleKeywords are the words of ufw's long rule form.
var ruleKeywords = map[string]bool{
	"from": true, "to": true, "port": true, "proto": true, "app": true, "on": true, "in": true, "out": true,
}

func anyAddr(s string) string {
	if s == "any" {
		return ""
	}
	return s
}

// The ways a rule can bear on the SSH login Davish uses.
const (
	grantsNone   = iota // does not let that login in
	grantsMaybe         // might: an interface, a profile or a name Davish cannot read
	grantsSurely        // lets it in
)

// sshLink is where the SSH login comes from and goes to, from the
// server's SSH_CONNECTION. Empty fields are unknown.
type sshLink struct {
	client, server string
	port           int
}

func parseSSHConnection(s string) sshLink {
	f := strings.Fields(s)
	if len(f) != 4 {
		return sshLink{}
	}
	port, _ := strconv.Atoi(f[3])
	return sshLink{client: f[0], server: f[2], port: port}
}

// grantsSSH tells how surely r lets the login in.
func (r ufwRule) grantsSSH(l sshLink) int {
	if r.action != "allow" && r.action != "limit" || r.dir == "out" || r.iface == "lo" {
		return grantsNone
	}
	level := grantsSurely
	lower := func(to int) {
		if to < level {
			level = to
		}
	}
	if r.iface != "" {
		lower(grantsMaybe)
	}
	lower(addrHolds(r.from, l.client))
	lower(addrHolds(r.to, l.server))
	if r.proto != "" && r.proto != "tcp" {
		return grantsNone
	}
	switch {
	case r.app != "":
		if strings.EqualFold(r.app, "OpenSSH") && l.port == 22 {
			break
		}
		lower(grantsMaybe)
	case r.port != "":
		lower(portHolds(r.port, l.port))
	}
	return level
}

// addrHolds tells whether a rule's address (empty for any) holds addr.
func addrHolds(rule, addr string) int {
	if rule == "" {
		return grantsSurely
	}
	if addr == "" {
		return grantsMaybe
	}
	if _, err := netip.ParseAddr(addr); err != nil {
		return grantsMaybe
	}
	if covers(rule, addr) {
		return grantsSurely
	}
	return grantsNone
}

// portHolds tells whether a port spec such as "22", "22/tcp",
// "80,443/tcp", "2000:2100/tcp" or "ssh" holds port.
func portHolds(spec string, port int) int {
	if p, proto, ok := strings.Cut(spec, "/"); ok {
		if proto != "tcp" {
			return grantsNone
		}
		spec = p
	}
	if port == 0 {
		return grantsMaybe
	}
	level := grantsNone
	for _, part := range strings.Split(spec, ",") {
		lo, hi, isRange := strings.Cut(part, ":")
		if !isRange {
			hi = lo
		}
		a, err1 := strconv.Atoi(lo)
		b, err2 := strconv.Atoi(hi)
		switch {
		case err1 == nil && err2 == nil:
			if a <= port && port <= b {
				return grantsSurely
			}
		case part == "ssh" || strings.EqualFold(part, "OpenSSH"):
			// The service name, and the profile openssh-server installs,
			// which `ufw show added` prints unquoted.
			if port == 22 {
				return grantsSurely
			}
		default:
			level = grantsMaybe // a service name ufw looks up
		}
	}
	return level
}

// checkRuleDelete refuses deleting line when it may be what lets the SSH
// login in and no other rule surely does. Refusing is the safe side: with
// ufw on and incoming denied by default, that delete would lock Davish
// and the user out. With ufw off it would happen at the next enable.
func checkRuleDelete(line string, added []string, l sshLink) error {
	target, err := parseRule(line)
	if err != nil {
		return err
	}
	if target.grantsSSH(l) == grantsNone {
		return nil
	}
	for _, other := range added {
		if strings.TrimSpace(other) == strings.TrimSpace(line) {
			continue
		}
		if r, err := parseRule(other); err == nil && r.grantsSSH(l) == grantsSurely {
			return nil
		}
	}
	return apperr.New(apperr.SecWouldLockOut, "this rule may be what lets SSH in, and no other rule surely does")
}

// ruleGoneExit is the exit code of a delete whose rule is no longer
// listed: something else changed the rules since they were read.
const ruleGoneExit = 3

// ruleScript is the delete as one shell line, without sudo: check the
// line is listed, delete the rule, check it is gone.
func ruleScript(line string) (string, error) {
	r, err := parseRule(line)
	if err != nil {
		return "", err
	}
	listed := "ufw show added | grep -qxF -e " + shellx.Quote(strings.TrimSpace(line))
	return listed + " || exit " + strconv.Itoa(ruleGoneExit) +
		"; " + shellx.Cmd("ufw", append([]string{"delete"}, r.args...)...).String() + " || exit" +
		"; ! " + listed + " || { echo 'ufw still lists the rule' >&2; exit 1; }", nil
}

// PlanDeleteRule gives the command that deletes the ufw rule line, as
// `ufw show added` lists it. root is whether the login is already root.
func PlanDeleteRule(line string, root bool) (Plan, error) {
	s, err := ruleScript(line)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Command: sudoForm("sudo -n ", s), Terminal: sudoForm("sudo ", s)}
	if root {
		p.Command = s
	}
	return p, nil
}

// sshConnectionLine prints the server's view of this SSH connection.
const sshConnectionLine = `printf '%s' "$SSH_CONNECTION"`

// DeleteRule runs command, which must be what PlanDeleteRule gave for
// line, unless the rule may be what lets SSH in (checkRuleDelete).
func (s *Service) DeleteRule(ctx context.Context, serverID, line, command string) error {
	asRoot, err := PlanDeleteRule(line, true)
	if err != nil {
		return err
	}
	withSudo, _ := PlanDeleteRule(line, false)
	if command != asRoot.Command && command != withSudo.Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	added, err := s.addedRules(ctx, serverID, command == withSudo.Command)
	if err != nil {
		return err
	}
	var link sshLink
	if res, err := s.run.RunLine(ctx, serverID, app, sshConnectionLine); err == nil && res.Exit == 0 {
		link = parseSSHConnection(string(res.Stdout))
	}
	if err := checkRuleDelete(line, added, link); err != nil {
		return err
	}
	res, err := s.runPlannedResult(ctx, serverID, asRoot, withSudo, command)
	if err != nil {
		return err
	}
	if res.Exit == ruleGoneExit {
		return apperr.New(apperr.FSStale, "the rule is no longer listed; refresh and try again")
	}
	return actionError(res)
}

// addedRules reads `ufw show added` as root, the way the delete will run.
func (s *Service) addedRules(ctx context.Context, serverID string, viaSudo bool) ([]string, error) {
	const line = "ufw show added"
	var out []byte
	switch {
	case viaSudo && s.root != nil:
		res, err := s.root.Run(ctx, serverID, app, line, nil)
		if err != nil {
			return nil, err
		}
		out = res.Stdout
	default:
		cmd := line
		if viaSudo {
			cmd = "sudo -n " + line
		}
		res, err := s.run.RunLine(ctx, serverID, app, cmd)
		if err != nil {
			return nil, err
		}
		if res.Exit != 0 {
			return nil, apperr.New(apperr.CmdNeedsRoot, "reading the ufw rules needs root")
		}
		out = res.Stdout
	}
	return addedLines(strings.Split(string(out), "\n")), nil
}

// addedLines keeps the rule lines of `ufw show added`.
func addedLines(lines []string) []string {
	out := []string{}
	for _, l := range lines {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "ufw ") {
			out = append(out, l)
		}
	}
	return out
}

// RuleSpec is a ufw rule to add, field by field (#325). Davish builds the
// command from these; nothing typed reaches the shell as it was typed.
type RuleSpec struct {
	Action string `json:"action"` // allow, deny, reject or limit
	// Port is one port, a range such as 6000:6010 or a list such as
	// 80,443; "" for every port, which needs From.
	Port string `json:"port"`
	// Proto is tcp, udp or "" for both. A range or a list needs one.
	Proto string `json:"proto"`
	// From is an address or range the rule is about, "" for anywhere.
	From string `json:"from"`
}

// maxPortList is how many ports ufw takes in one list.
const maxPortList = 15

// portSpec checks a port, range or list and gives it back cleaned.
func portSpec(s string) (string, bool) {
	parts := strings.Split(strings.TrimSpace(s), ",")
	if len(parts) > maxPortList {
		return "", false
	}
	port := func(p string) (int, bool) {
		n, err := strconv.Atoi(p)
		return n, err == nil && n >= 1 && n <= 65535 && strconv.Itoa(n) == p
	}
	for i, p := range parts {
		p = strings.TrimSpace(p)
		lo, hi, isRange := strings.Cut(p, ":")
		a, ok := port(lo)
		if !ok {
			return "", false
		}
		if isRange {
			b, ok := port(hi)
			if !ok || b <= a {
				return "", false
			}
		}
		parts[i] = p
	}
	return strings.Join(parts, ","), true
}

// ruleArgs gives the words after "ufw" for spec, in the form `ufw show
// added` prints back.
func ruleArgs(spec RuleSpec) ([]string, error) {
	bad := func(why string) ([]string, error) { return nil, apperr.New(apperr.InvalidInput, why) }
	switch spec.Action {
	case "allow", "deny", "reject", "limit":
	default:
		return bad("unknown rule action")
	}
	switch spec.Proto {
	case "", "tcp", "udp":
	default:
		return bad("the protocol is tcp, udp or both")
	}
	port := ""
	if strings.TrimSpace(spec.Port) != "" {
		p, ok := portSpec(spec.Port)
		if !ok {
			return bad("not a port, range or list of ports")
		}
		if strings.ContainsAny(p, ":,") && spec.Proto == "" {
			return bad("a range or a list of ports needs tcp or udp")
		}
		port = p
	}
	from := ""
	if strings.TrimSpace(spec.From) != "" {
		a, err := address(spec.From)
		if err != nil {
			return nil, err
		}
		from = a
	}
	if port == "" && from == "" {
		return bad("a rule needs a port or an address")
	}
	if port == "" && spec.Proto != "" {
		return bad("a protocol needs a port")
	}
	if from == "" {
		if spec.Proto != "" {
			port += "/" + spec.Proto
		}
		return []string{spec.Action, port}, nil
	}
	args := []string{spec.Action, "from", from}
	if port != "" {
		args = append(args, "to", "any", "port", port)
		if spec.Proto != "" {
			args = append(args, "proto", spec.Proto)
		}
	}
	return args, nil
}

// PlanAddRule gives the command that adds spec. ufw appends it after the
// rules there, and the first rule that matches decides.
func PlanAddRule(spec RuleSpec, root bool) (Plan, error) {
	args, err := ruleArgs(spec)
	if err != nil {
		return Plan{}, err
	}
	line := shellx.Cmd("ufw", args...).String()
	p := Plan{Command: "sudo -n " + line, Terminal: "sudo " + line}
	if root {
		p.Command = line
	}
	return p, nil
}

// checkRuleAdd refuses a deny or reject that may shut out the SSH login
// Davish uses: the connection it is on, and the user's way back in.
func checkRuleAdd(spec RuleSpec, l sshLink) error {
	if spec.Action != "deny" && spec.Action != "reject" {
		return nil
	}
	args, err := ruleArgs(spec)
	if err != nil {
		return err
	}
	r, err := parseRule("ufw " + strings.Join(args, " "))
	if err != nil {
		return err
	}
	r.action = "allow" // what it would let in, had it been an allow
	if r.grantsSSH(l) != grantsNone {
		return apperr.New(apperr.SecWouldLockOut, "this rule may refuse the SSH login Davish uses")
	}
	return nil
}

// AddRule runs command, which must be what PlanAddRule gave for spec,
// unless it may shut out the SSH login (checkRuleAdd).
func (s *Service) AddRule(ctx context.Context, serverID string, spec RuleSpec, command string) error {
	asRoot, err := PlanAddRule(spec, true)
	if err != nil {
		return err
	}
	withSudo, _ := PlanAddRule(spec, false)
	if command != asRoot.Command && command != withSudo.Command {
		return apperr.New(apperr.FSStale, "the command changed since it was confirmed")
	}
	var link sshLink
	if res, err := s.run.RunLine(ctx, serverID, app, sshConnectionLine); err == nil && res.Exit == 0 {
		link = parseSSHConnection(string(res.Stdout))
	}
	if err := checkRuleAdd(spec, link); err != nil {
		return err
	}
	return s.runPlanned(ctx, serverID, asRoot, withSudo, command)
}
