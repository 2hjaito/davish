package nginx

import (
	"context"
	"strings"

	"davish/internal/apperr"
)

// Where Apache keeps its sites: Debian and Ubuntu split them like nginx,
// RHEL, Fedora and their kin put them in conf.d or the main file.
const (
	ApacheDebian    = "/etc/apache2"
	ApacheAvailable = "/etc/apache2/sites-available"
	ApacheEnabled   = "/etc/apache2/sites-enabled"
	ApacheRHEL      = "/etc/httpd"
	ApacheConfD     = "/etc/httpd/conf.d"
	ApacheMain      = "/etc/httpd/conf/httpd.conf"
)

// ListApache returns Apache's sites. On Debian and Ubuntu those of
// sites-available turn on and off with a link, as nginx's do.
func (s *Service) ListApache(_ context.Context, serverID string) ([]Site, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return nil, err
	}
	var l layout
	switch {
	case exists(sc, ApacheDebian):
		l = layout{available: ApacheAvailable, enabled: ApacheEnabled, parse: ParseApache, toggle: true}
	case exists(sc, ApacheRHEL):
		l = layout{confDirs: []string{ApacheConfD}, parse: ParseApache}
		if exists(sc, ApacheMain) {
			l.files = []string{ApacheMain}
		}
	default:
		return nil, apperr.New(apperr.CmdMissing, "Apache is not installed on the server")
	}
	return s.withCerts(sc, serverID, listLayout(sftpFS{sc}, l)), nil
}

// ParseApache reads the VirtualHost blocks of an Apache config file. It
// does not follow Include: sites are read file by file.
func ParseApache(src string) Parsed {
	p := Parsed{Servers: []Server{}, Upstreams: []string{}}
	host := -1
	for _, line := range apacheLines(src) {
		words := apacheWords(line.text)
		if len(words) == 0 {
			continue
		}
		head := strings.ToLower(words[0])
		switch {
		case head == "<virtualhost":
			p.Servers = append(p.Servers, Server{Names: []string{}, Listen: apacheAddrs(words[1:]), Certs: []string{}, ProxyPass: []string{}, Line: line.n})
			host = len(p.Servers) - 1
		case head == "</virtualhost>":
			host = -1
		case head == "<proxy" && len(words) > 1:
			if name, ok := strings.CutPrefix(strings.TrimSuffix(words[1], ">"), "balancer://"); ok {
				p.Upstreams = append(p.Upstreams, name)
			}
		case host >= 0:
			apacheDirective(&p.Servers[host], head, words[1:])
		}
	}
	return p
}

func apacheDirective(s *Server, head string, args []string) {
	if len(args) == 0 {
		return
	}
	switch head {
	case "servername":
		s.Names = append(s.Names, args[0])
	case "serveralias":
		s.Names = append(s.Names, args...)
	case "documentroot":
		s.Root = args[0]
	case "sslengine":
		if strings.EqualFold(args[0], "on") {
			s.SSL = true
		}
	case "sslcertificatefile":
		s.Certs = append(s.Certs, args[0])
		s.SSL = true
	case "proxypass":
		// ProxyPass [path] url [key=value...]; inside <Location> the path
		// is left out. "!" keeps a path from the proxy.
		var pos []string
		for _, a := range args {
			if !strings.Contains(a, "=") || strings.Contains(a, "://") {
				pos = append(pos, a)
			}
		}
		if len(pos) == 0 {
			return
		}
		if url := pos[min(1, len(pos)-1)]; url != "!" {
			s.ProxyPass = append(s.ProxyPass, url)
		}
	}
}

// apacheAddrs turns the addresses of <VirtualHost a b> into listen values.
func apacheAddrs(words []string) []string {
	out := []string{}
	for _, w := range words {
		if w = strings.TrimSuffix(w, ">"); w != "" {
			out = append(out, w)
		}
	}
	return out
}

type apacheLine struct {
	text string
	n    int
}

// apacheLines joins lines continued with a trailing backslash and drops
// comments, keeping the number of each line's first physical line.
func apacheLines(src string) []apacheLine {
	var out []apacheLine
	var cur strings.Builder
	start := 0
	for i, raw := range strings.Split(src, "\n") {
		raw = strings.TrimRight(raw, "\r")
		if cur.Len() == 0 {
			start = i + 1
			if t := strings.TrimSpace(raw); strings.HasPrefix(t, "#") {
				continue
			}
		}
		if strings.HasSuffix(raw, "\\") {
			cur.WriteString(strings.TrimSuffix(raw, "\\"))
			cur.WriteByte(' ')
			continue
		}
		cur.WriteString(raw)
		out = append(out, apacheLine{text: cur.String(), n: start})
		cur.Reset()
	}
	if cur.Len() > 0 {
		out = append(out, apacheLine{text: cur.String(), n: start})
	}
	return out
}

// apacheWords splits a directive into words, keeping quoted words whole.
func apacheWords(line string) []string {
	var out []string
	i := 0
	for i < len(line) {
		switch c := line[i]; c {
		case ' ', '\t':
			i++
		case '"', '\'':
			j := i + 1
			for j < len(line) && line[j] != c {
				if line[j] == '\\' {
					j++
				}
				j++
			}
			out = append(out, line[i+1:min(j, len(line))])
			i = j + 1
		default:
			j := i
			for j < len(line) && line[j] != ' ' && line[j] != '\t' {
				j++
			}
			out = append(out, line[i:j])
			i = j
		}
	}
	return out
}
