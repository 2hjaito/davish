package sshconfig

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// maxKnownHosts bounds what is read from known_hosts.
const maxKnownHosts = 2000

// KnownHosts reads the hosts of ~/.ssh/known_hosts under home (never writes
// it) as hosts to import, logging in as user on the port each line names
// (22 unless written [host]:port). Lines that cannot name one host are
// skipped: hashed names (HashKnownHosts), @cert-authority and @revoked,
// patterns with * ? or !. A line with several names (host,1.2.3.4) gives
// its first. A missing file is an empty list.
func KnownHosts(home, user string) ([]Host, error) {
	f, err := os.Open(filepath.Join(home, ".ssh", "known_hosts")) //nolint:gosec // the user's own known_hosts
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read only
	return parseKnownHosts(f, user), nil
}

func parseKnownHosts(r io.Reader, user string) []Host {
	var out []Host
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == '@' || line[0] == '|' {
			continue
		}
		names, _, _ := strings.Cut(line, " ")
		first, _, _ := strings.Cut(names, ",")
		host, port, ok := knownHostName(first)
		if !ok {
			continue
		}
		key := net.JoinHostPort(host, strconv.Itoa(port))
		if seen[key] {
			continue
		}
		seen[key] = true
		alias := host
		if port != 22 {
			alias = key
		}
		out = append(out, Host{Alias: alias, HostName: host, User: user, Port: port, FromKnownHosts: true})
		if len(out) == maxKnownHosts {
			break
		}
	}
	return out
}

// knownHostName reads one name of a known_hosts line: host, or [host]:port.
func knownHostName(s string) (string, int, bool) {
	if s == "" || strings.ContainsAny(s, "*?!|") {
		return "", 0, false
	}
	port := 22
	if strings.HasPrefix(s, "[") {
		end := strings.Index(s, "]:")
		if end < 0 {
			return "", 0, false
		}
		p, err := strconv.Atoi(s[end+2:])
		if err != nil || p < 1 || p > 65535 {
			return "", 0, false
		}
		s, port = s[1:end], p
	}
	if s == "" || strings.ContainsAny(s, " \t[]/@") {
		return "", 0, false
	}
	return s, port, true
}

// withKnownHosts adds to hosts the ones known_hosts has that ~/.ssh/config
// does not already name (same host and port, or an alias equal to the
// known host), so nothing is listed twice.
func withKnownHosts(hosts, known []Host) []Host {
	have := map[string]bool{}
	for _, h := range hosts {
		have[net.JoinHostPort(h.HostName, strconv.Itoa(h.Port))] = true
		have["alias:"+h.Alias] = true
	}
	for _, k := range known {
		if have[net.JoinHostPort(k.HostName, strconv.Itoa(k.Port))] || have["alias:"+k.Alias] {
			continue
		}
		hosts = append(hosts, k)
	}
	return hosts
}
