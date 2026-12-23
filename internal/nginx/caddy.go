package nginx

import (
	"context"
	"path"
	"strings"

	"davish/internal/apperr"
)

// Where Caddy's packages keep its config.
const (
	CaddyDir  = "/etc/caddy"
	Caddyfile = "/etc/caddy/Caddyfile"
)

// maxImports caps the files a Caddyfile's imports add to the list.
const maxImports = 200

// ListCaddy returns the site blocks of the Caddyfile and of the files its
// top-level imports name, one entry per file, read only.
func (s *Service) ListCaddy(_ context.Context, serverID string) ([]Site, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return nil, err
	}
	if !exists(sc, Caddyfile) {
		return nil, apperr.New(apperr.CmdMissing, "Caddy is not installed on the server")
	}
	fsys := sftpFS{sc}
	main := Site{Name: path.Base(Caddyfile), Path: Caddyfile, Kind: KindConf, Enabled: true}
	readSite(fsys, &main, ParseCaddy)
	out := []Site{main}
	text, err := fsys.read(Caddyfile)
	if err == nil {
		seen := map[string]bool{Caddyfile: true}
		var more []Site
		for _, pattern := range CaddyImports(text) {
			if !path.IsAbs(pattern) {
				pattern = path.Join(CaddyDir, pattern)
			}
			matches, err := sc.Glob(pattern)
			if err != nil {
				continue
			}
			for _, p := range matches {
				if seen[p] || len(seen) > maxImports {
					continue
				}
				seen[p] = true
				if fi, err := sc.Stat(p); err != nil || fi.IsDir() {
					continue
				}
				site := Site{Name: strings.TrimPrefix(p, CaddyDir+"/"), Path: p, Kind: KindConf, Enabled: true}
				readSite(fsys, &site, ParseCaddy)
				more = append(more, site)
			}
		}
		sortSites(more)
		out = append(out, more...)
	}
	return s.withCerts(sc, serverID, out), nil
}

// caddyLine is one line of a Caddyfile split into tokens.
type caddyLine struct {
	words []string
	n     int
}

// caddyLines splits a Caddyfile into lines of tokens, dropping comments
// and quotes. A token is a brace only when it stands alone, so
// placeholders such as {host} stay words.
func caddyLines(src string) []caddyLine {
	var out []caddyLine
	for i, raw := range strings.Split(src, "\n") {
		var words []string
		line := strings.TrimRight(raw, "\r")
		j := 0
		for j < len(line) {
			c := line[j]
			switch {
			case c == ' ' || c == '\t':
				j++
			case c == '#' && (j == 0 || line[j-1] == ' ' || line[j-1] == '\t'):
				j = len(line)
			case c == '"' || c == '`':
				k := j + 1
				for k < len(line) && line[k] != c {
					if c == '"' && line[k] == '\\' {
						k++
					}
					k++
				}
				words = append(words, line[j+1:min(k, len(line))])
				j = k + 1
			default:
				k := j
				for k < len(line) && line[k] != ' ' && line[k] != '\t' {
					k++
				}
				words = append(words, line[j:k])
				j = k
			}
		}
		if len(words) > 0 {
			out = append(out, caddyLine{words: words, n: i + 1})
		}
	}
	return out
}

// CaddyImports returns what the top-level import lines of a Caddyfile
// name. Imports inside a site use snippets and are left out.
func CaddyImports(src string) []string {
	var out []string
	var stack []string
	for _, l := range caddyLines(src) {
		w := l.words
		if len(stack) == 0 && w[0] == "import" && len(w) > 1 {
			out = append(out, w[1])
		}
		stack = caddyStack(stack, w)
	}
	return out
}

// ParseCaddy reads the site blocks of a Caddyfile. Snippets, the global
// options block and named routes are skipped; imports are not followed.
func ParseCaddy(src string) Parsed {
	p := Parsed{Servers: []Server{}, Upstreams: []string{}}
	lines := caddyLines(src)
	if len(lines) == 0 {
		return p
	}
	// Without braces the first line is the only site's address and the
	// rest of the file is that site.
	if first := lines[0].words; first[len(first)-1] != "{" && first[0] != "import" {
		s := caddySite(first, lines[0].n)
		var stack []string
		for _, l := range lines[1:] {
			caddyDirective(&s, stack, l.words)
			stack = caddyStack(stack, l.words)
		}
		p.Servers = append(p.Servers, s)
		return p
	}
	site := -1 // index in p.Servers of the block being read, -1 outside one
	var stack []string
	for _, l := range lines {
		w := l.words
		if len(stack) == 0 {
			site = -1
			if w[len(w)-1] == "{" {
				head := w[:len(w)-1]
				if len(head) > 0 && !strings.HasPrefix(head[0], "(") && !strings.HasPrefix(head[0], "&(") {
					p.Servers = append(p.Servers, caddySite(head, l.n))
					site = len(p.Servers) - 1
				}
				stack = []string{""}
			}
			continue
		}
		if site >= 0 {
			caddyDirective(&p.Servers[site], stack[1:], w)
		}
		stack = caddyStack(stack, w)
	}
	return p
}

// caddyStack is the stack of enclosing directives after a line.
func caddyStack(stack, w []string) []string {
	for _, x := range w {
		switch x {
		case "{":
			stack = append(stack, w[0])
		case "}":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	return stack
}

// caddySite starts a site from its addresses.
func caddySite(addrs []string, line int) Server {
	s := Server{Names: []string{}, Listen: []string{}, Certs: []string{}, ProxyPass: []string{}, Line: line}
	for _, a := range addrs {
		for _, x := range strings.Split(a, ",") {
			if x = strings.TrimSpace(x); x == "" {
				continue
			}
			s.Listen = append(s.Listen, x)
			host, https := caddyHost(x)
			if host != "" {
				s.Names = append(s.Names, host)
			}
			if https {
				s.SSL = true
			}
		}
	}
	return s
}

// caddyHost returns the host of a site address and whether Caddy serves
// it over HTTPS: it does for any address with a host, unless the address
// says http:// or a port without a host.
func caddyHost(addr string) (string, bool) {
	scheme := ""
	if i := strings.Index(addr, "://"); i >= 0 {
		scheme, addr = addr[:i], addr[i+3:]
	}
	if i := strings.Index(addr, "/"); i >= 0 {
		addr = addr[:i]
	}
	host := addr
	if strings.HasPrefix(host, "[") {
		if i := strings.Index(host, "]"); i >= 0 {
			host = host[1:i]
		}
	} else if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	switch {
	case scheme == "https":
		return host, true
	case scheme == "http", host == "", strings.HasSuffix(addr, ":80"):
		return host, false
	}
	return host, true
}

// caddyDirective records one directive line inside a site; stack holds
// the directives whose blocks enclose it.
func caddyDirective(s *Server, stack []string, w []string) {
	args := w[1:]
	if len(args) > 0 && args[len(args)-1] == "{" {
		args = args[:len(args)-1]
	}
	in := ""
	if len(stack) > 0 {
		in = stack[len(stack)-1]
	}
	switch {
	case w[0] == "root" && len(args) > 0 && s.Root == "":
		s.Root = args[len(args)-1]
	case w[0] == "reverse_proxy":
		for _, a := range args {
			if !strings.HasPrefix(a, "@") && !strings.HasPrefix(a, "/") && a != "*" {
				s.ProxyPass = append(s.ProxyPass, a)
			}
		}
	case w[0] == "to" && in == "reverse_proxy":
		s.ProxyPass = append(s.ProxyPass, args...)
	case w[0] == "tls" && len(args) >= 2 && in == "":
		s.Certs = append(s.Certs, args[0])
		s.SSL = true
	}
}
