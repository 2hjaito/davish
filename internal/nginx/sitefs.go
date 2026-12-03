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

// listSites returns the sites of sites-available, sites-enabled and
// conf.d, sorted by name, read but without their certificates.
func listSites(fsys siteFS) []Site {
	sites := map[string]*Site{}
	for _, name := range fsys.names(DirAvailable) {
		sites[name] = &Site{Name: name, Path: path.Join(DirAvailable, name), Kind: KindSite, Toggleable: true}
	}
	for _, name := range fsys.names(DirEnabled) {
		p := path.Join(DirEnabled, name)
		link, err := fsys.isLink(p)
		if err != nil {
			continue
		}
		site := sites[name]
		if link {
			target, err := fsys.readLink(p)
			if err == nil && site != nil && resolve(DirEnabled, target) == site.Path {
				site.Enabled = true
				continue
			}
			// A link to somewhere else: shown as its own site, read
			// through the link.
		}
		sites["enabled:"+name] = &Site{Name: name, Path: p, Kind: KindSite, Enabled: true}
	}
	for _, name := range fsys.names(DirConfD) {
		if strings.HasSuffix(name, ".conf") {
			sites["conf:"+name] = &Site{Name: name, Path: path.Join(DirConfD, name), Kind: KindConf, Enabled: true}
		}
	}

	out := make([]Site, 0, len(sites))
	for _, site := range sites {
		readSite(fsys, site)
		out = append(out, *site)
	}
	sortSites(out)
	return out
}

// readSite parses the site's file into its server blocks and upstreams.
func readSite(fsys siteFS, site *Site) {
	site.Servers, site.Upstreams, site.Certs = []Server{}, []string{}, []Cert{}
	text, err := fsys.read(site.Path)
	if err != nil {
		site.Error = "unreadable"
		return
	}
	p := Parse(text)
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
