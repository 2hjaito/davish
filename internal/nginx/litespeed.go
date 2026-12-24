package nginx

import (
	"context"
	"path"
	"slices"
	"strings"

	"davish/internal/apperr"
)

// Where OpenLiteSpeed keeps its config: one main file that names each
// virtual host and its own config file.
const (
	LiteSpeedRoot   = "/usr/local/lsws"
	LiteSpeedConfig = "/usr/local/lsws/conf/httpd_config.conf"
)

// maxVhosts caps the virtual hosts read from the main config.
const maxVhosts = 200

// LiteVhost is a virtualhost block of the main config.
type LiteVhost struct {
	Name string
	// Root is vhRoot, its variables replaced.
	Root string
	// Config is configFile, its variables replaced; empty when the
	// block holds the settings itself.
	Config string
	// Line is where the block starts in the main config.
	Line int
}

// LiteMap is what the listeners say about one virtual host.
type LiteMap struct {
	Domains []string
	Listen  []string
	// SSL is set when a secure listener maps it.
	SSL bool
	// Certs are the certFile of its secure listeners.
	Certs []string
}

// LiteMain is what the main config declares.
type LiteMain struct {
	Vhosts []LiteVhost
	// Maps is by virtual host name.
	Maps map[string]*LiteMap
}

// ListLiteSpeed returns OpenLiteSpeed's virtual hosts, one entry each, read
// only. A virtual host no listener maps serves nothing and shows as off.
func (s *Service) ListLiteSpeed(_ context.Context, serverID string) ([]Site, error) {
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return nil, err
	}
	if !exists(sc, LiteSpeedConfig) {
		return nil, apperr.New(apperr.CmdMissing, "OpenLiteSpeed is not installed on the server")
	}
	fsys := sftpFS{sc}
	text, err := fsys.read(LiteSpeedConfig)
	if err != nil {
		main := Site{Name: path.Base(LiteSpeedConfig), Path: LiteSpeedConfig, Kind: KindConf, Servers: []Server{}, Upstreams: []string{}, Certs: []Cert{}, Error: "unreadable"}
		return []Site{main}, nil
	}
	return s.withCerts(sc, serverID, liteSites(fsys, ParseLiteMain(text))), nil
}

// liteSites reads the config file of each virtual host in main.
func liteSites(fsys siteFS, main LiteMain) []Site {
	out := []Site{}
	for _, v := range main.Vhosts {
		m := main.Maps[v.Name]
		site := Site{Name: v.Name, Path: v.Config, Kind: KindConf, Enabled: m != nil, Servers: []Server{}, Upstreams: []string{}, Certs: []Cert{}}
		srv := Server{Names: []string{}, Listen: []string{}, Certs: []string{}, ProxyPass: []string{}, Root: v.Root, Line: 1}
		if m != nil {
			srv.Names, srv.Listen, srv.SSL = m.Domains, m.Listen, m.SSL
		}
		if v.Config == "" {
			site.Path, srv.Line = LiteSpeedConfig, v.Line
		} else if text, err := fsys.read(v.Config); err != nil {
			site.Error = "unreadable"
		} else {
			vh := ParseLiteVhost(text)
			if vh.DocRoot != "" {
				srv.Root = liteVars(vh.DocRoot, v.Name, v.Root)
			}
			srv.ProxyPass = vh.Proxies
			srv.Certs = vh.Certs
			srv.SSL = srv.SSL || len(vh.Certs) > 0
		}
		// The listener's certificate serves the virtual hosts that have
		// none of their own.
		if len(srv.Certs) == 0 && m != nil {
			srv.Certs = m.Certs
		}
		site.Servers = []Server{srv}
		out = append(out, site)
	}
	sortSites(out)
	return out
}

// ParseLiteMain reads the virtualhost and listener blocks of OpenLiteSpeed's
// main config. vhTemplate members are not read.
func ParseLiteMain(src string) LiteMain {
	out := LiteMain{Vhosts: []LiteVhost{}, Maps: map[string]*LiteMap{}}
	type listener struct {
		addr   string
		secure bool
		cert   string
		maps   [][]string
	}
	var vh *LiteVhost
	var ln *listener
	depth := 0
	finish := func() {
		if ln == nil {
			return
		}
		for _, m := range ln.maps {
			lm := out.Maps[m[0]]
			if lm == nil {
				lm = &LiteMap{Domains: []string{}, Listen: []string{}, Certs: []string{}}
				out.Maps[m[0]] = lm
			}
			for _, d := range m[1:] {
				if d != "*" && !slices.Contains(lm.Domains, d) {
					lm.Domains = append(lm.Domains, d)
				}
			}
			if ln.addr != "" && !slices.Contains(lm.Listen, ln.addr) {
				lm.Listen = append(lm.Listen, ln.addr)
			}
			if ln.secure {
				lm.SSL = true
				if ln.cert != "" && !slices.Contains(lm.Certs, ln.cert) {
					lm.Certs = append(lm.Certs, ln.cert)
				}
			}
		}
		ln = nil
	}
	for _, l := range liteLines(src) {
		w := l.words
		switch {
		case w[len(w)-1] == "{":
			if depth == 0 && len(w) == 3 {
				switch strings.ToLower(w[0]) {
				case "virtualhost":
					if len(out.Vhosts) < maxVhosts {
						out.Vhosts = append(out.Vhosts, LiteVhost{Name: w[1], Line: l.n})
						vh = &out.Vhosts[len(out.Vhosts)-1]
					}
				case "listener":
					ln = &listener{}
				}
			}
			depth++
		case w[0] == "}":
			if depth--; depth == 0 {
				if vh != nil {
					vh.Root = liteVars(vh.Root, vh.Name, "")
					vh.Config = liteVars(vh.Config, vh.Name, vh.Root)
				}
				vh = nil
				finish()
			}
		case depth == 1 && len(w) > 1:
			key, val := strings.ToLower(w[0]), w[1]
			switch {
			case vh != nil && key == "vhroot":
				vh.Root = val
			case vh != nil && key == "configfile":
				vh.Config = val
			case ln != nil && key == "address":
				ln.addr = val
			case ln != nil && key == "secure":
				ln.secure = val == "1"
			case ln != nil && key == "certfile":
				ln.cert = liteVars(val, "", "")
			case ln != nil && key == "map":
				ln.maps = append(ln.maps, liteDomains(w[1:]))
			}
		}
	}
	return out
}

// LiteVhostConf is what a virtual host's own config declares.
type LiteVhostConf struct {
	DocRoot string
	// Certs are the certFile of its vhssl block.
	Certs []string
	// Proxies are the addresses of its proxy external apps.
	Proxies []string
}

// ParseLiteVhost reads a virtual host's config file. Only the external apps
// of type proxy count as proxies: the others run PHP or CGI.
func ParseLiteVhost(src string) LiteVhostConf {
	out := LiteVhostConf{Certs: []string{}, Proxies: []string{}}
	var block string
	var addr, kind string
	depth := 0
	for _, l := range liteLines(src) {
		w := l.words
		switch {
		case w[len(w)-1] == "{":
			if depth == 0 {
				block = strings.ToLower(w[0])
				addr, kind = "", ""
			}
			depth++
		case w[0] == "}":
			if depth--; depth == 0 {
				if block == "extprocessor" && kind == "proxy" && addr != "" && !slices.Contains(out.Proxies, addr) {
					out.Proxies = append(out.Proxies, addr)
				}
				block = ""
			}
		case len(w) > 1:
			key, val := strings.ToLower(w[0]), w[1]
			switch {
			case depth == 0 && key == "docroot":
				out.DocRoot = val
			case depth == 1 && block == "vhssl" && key == "certfile":
				out.Certs = append(out.Certs, liteVars(val, "", ""))
			case depth == 1 && block == "extprocessor" && key == "type":
				kind = strings.ToLower(val)
			case depth == 1 && block == "extprocessor" && key == "address":
				addr = val
			}
		}
	}
	return out
}

// liteVars replaces the variables OpenLiteSpeed allows in paths. An empty
// name or root leaves its variable as it is.
func liteVars(p, name, root string) string {
	p = strings.ReplaceAll(p, "$SERVER_ROOT", LiteSpeedRoot)
	if name != "" {
		p = strings.ReplaceAll(p, "$VH_NAME", name)
	}
	if root != "" {
		p = strings.ReplaceAll(p, "$VH_ROOT", strings.TrimSuffix(root, "/"))
		p = strings.ReplaceAll(p, "//", "/")
	}
	return p
}

// liteDomains splits "map <vhost> a.com, www.a.com" into the virtual host
// and its domains.
func liteDomains(args []string) []string {
	return strings.FieldsFunc(strings.Join(args, " "), func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
}

type liteLine struct {
	words []string
	n     int
}

// liteLines splits a config into the words of each line, dropping comments
// and empty lines. A brace that ends a line is a word of its own.
func liteLines(src string) []liteLine {
	var out []liteLine
	for i, raw := range strings.Split(src, "\n") {
		t := strings.TrimSpace(raw)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		open := strings.HasSuffix(t, "{") && t != "{"
		words := strings.Fields(strings.TrimSuffix(t, "{"))
		if open {
			words = append(words, "{")
		}
		if len(words) > 0 {
			out = append(out, liteLine{words: words, n: i + 1})
		}
	}
	return out
}
