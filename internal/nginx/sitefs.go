package nginx

import (
	"os"
	"path"
	"sort"
	"strings"

	"github.com/pkg/sftp"
)

// siteFS is where List reads sites from: the server over SFTP, or a copy
// out of a container.
type siteFS interface {
	// names lists the files and links directly in dir.
	names(dir string) []string
	isLink(p string) (bool, error)
	readLink(p string) (string, error)
	// read returns a file's text, following links.
	read(p string) (string, error)
}

// sftpFS reads the server itself.
type sftpFS struct{ sc *sftp.Client }

func (f sftpFS) names(dir string) []string { return dirNames(f.sc, dir) }

func (f sftpFS) isLink(p string) (bool, error) {
	fi, err := f.sc.Lstat(p)
	if err != nil {
		return false, err
	}
	return fi.Mode()&os.ModeSymlink != 0, nil
}

func (f sftpFS) readLink(p string) (string, error) { return f.sc.ReadLink(p) }

func (f sftpFS) read(p string) (string, error) { return readFile(f.sc, p) }

// layout is where a web server keeps its site files.
type layout struct {
	available, enabled string
	// confDirs hold files that are always on; only names ending in .conf
	// count.
	confDirs []string
	// files are single files that are always on, such as a main config
	// that may hold sites itself.
	files []string
	parse func(string) Parsed
	// toggle tells whether Davish turns the sites of available on and off.
	toggle bool
}

var nginxLayout = layout{available: DirAvailable, enabled: DirEnabled, confDirs: []string{DirConfD}, parse: Parse, toggle: true}

// listSites returns the sites of sites-available, sites-enabled and
// conf.d, sorted by name, read but without their certificates.
func listSites(fsys siteFS) []Site { return listLayout(fsys, nginxLayout) }

// listLayout returns the sites of l, sorted by name, read but without
// their certificates.
func listLayout(fsys siteFS, l layout) []Site {
	sites := map[string]*Site{}
	if l.available != "" {
		for _, name := range fsys.names(l.available) {
			sites[name] = &Site{Name: name, Path: path.Join(l.available, name), Kind: KindSite, Toggleable: l.toggle}
		}
	}
	var enabled []string
	if l.enabled != "" {
		enabled = fsys.names(l.enabled)
	}
	for _, name := range enabled {
		p := path.Join(l.enabled, name)
		link, err := fsys.isLink(p)
		if err != nil {
			continue
		}
		site := sites[name]
		if link {
			target, err := fsys.readLink(p)
			if err == nil && site != nil && resolve(l.enabled, target) == site.Path {
				site.Enabled = true
				continue
			}
			// A link to somewhere else: shown as its own site, read
			// through the link.
		}
		sites["enabled:"+name] = &Site{Name: name, Path: p, Kind: KindSite, Enabled: true}
	}
	for _, dir := range l.confDirs {
		for _, name := range fsys.names(dir) {
			if strings.HasSuffix(name, ".conf") {
				sites["conf:"+dir+"/"+name] = &Site{Name: name, Path: path.Join(dir, name), Kind: KindConf, Enabled: true}
			}
		}
	}
	for _, p := range l.files {
		sites["file:"+p] = &Site{Name: path.Base(p), Path: p, Kind: KindConf, Enabled: true}
	}

	out := make([]Site, 0, len(sites))
	for _, site := range sites {
		readSite(fsys, site, l.parse)
		out = append(out, *site)
	}
	sortSites(out)
	return out
}

// readSite parses the site's file into its server blocks and upstreams.
func readSite(fsys siteFS, site *Site, parse func(string) Parsed) {
	site.Servers, site.Upstreams, site.Certs = []Server{}, []string{}, []Cert{}
	text, err := fsys.read(site.Path)
	if err != nil {
		site.Error = "unreadable"
		return
	}
	p := parse(text)
	site.Servers, site.Upstreams = p.Servers, p.Upstreams
}

func sortSites(out []Site) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Path < out[j].Path
	})
}
