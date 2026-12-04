package nginx

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// maxConfigFile is the largest config file read, as over SFTP.
const maxConfigFile = 1 << 20

// tree is what docker cp printed for paths copied out of a container, kept
// in memory by absolute path: files, links and folders.
type tree struct {
	files map[string][]byte
	links map[string]string
	dirs  map[string]bool
	// big are files over maxConfigFile, listed but never read.
	big map[string]bool
}

func newTree() *tree {
	return &tree{files: map[string][]byte{}, links: map[string]string{}, dirs: map[string]bool{}, big: map[string]bool{}}
}

var errNotInTree = errors.New("not in the copy")

// add reads archive, the tar stream of "docker cp <c>:src -". Members are
// named from src's own name ("nginx/conf.d/x" for /etc/nginx), or from
// inside it ("./conf.d/x") with some runtimes; both land under src.
func (t *tree) add(src string, archive []byte) error {
	type member struct {
		name string
		hdr  *tar.Header
		data []byte
	}
	var members []member
	r := tar.NewReader(bytes.NewReader(archive))
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(path.Clean("/"+h.Name), "/")
		m := member{name: name, hdr: h}
		if h.Typeflag == tar.TypeReg && h.Size <= maxConfigFile {
			if m.data, err = io.ReadAll(io.LimitReader(r, maxConfigFile)); err != nil {
				return err
			}
		}
		members = append(members, m)
	}
	if len(members) == 0 {
		return errors.New("empty copy")
	}

	base := path.Base(src)
	fromName := true
	for _, m := range members {
		if m.name != base && !strings.HasPrefix(m.name, base+"/") {
			fromName = false
			break
		}
	}
	at := func(name string) string {
		if fromName {
			return path.Join(path.Dir(src), name)
		}
		return path.Join(src, name)
	}
	for _, m := range members {
		p := at(m.name)
		switch m.hdr.Typeflag {
		case tar.TypeDir:
			t.dirs[p] = true
		case tar.TypeSymlink:
			t.links[p] = m.hdr.Linkname
		case tar.TypeReg:
			if m.hdr.Size > maxConfigFile {
				t.big[p] = true
			} else {
				t.files[p] = m.data
			}
		}
	}
	return nil
}

// names lists the files and links directly in dir, like dirNames: no
// folders, hidden files or editor and package leftovers.
func (t *tree) names(dir string) []string {
	var out []string
	add := func(p string) {
		if path.Dir(p) != dir {
			return
		}
		if n := path.Base(p); !strings.HasPrefix(n, ".") && !strings.HasSuffix(n, "~") && !strings.Contains(n, ".dpkg-") {
			out = append(out, n)
		}
	}
	for p := range t.files {
		add(p)
	}
	for p := range t.big {
		add(p)
	}
	for p := range t.links {
		add(p)
	}
	sort.Strings(out)
	return out
}

func (t *tree) has(p string) bool {
	_, file := t.files[p]
	_, link := t.links[p]
	return file || link || t.big[p] || t.dirs[p]
}

func (t *tree) isLink(p string) (bool, error) {
	if !t.has(p) {
		return false, fs.ErrNotExist
	}
	_, link := t.links[p]
	return link, nil
}

func (t *tree) readLink(p string) (string, error) {
	target, ok := t.links[p]
	if !ok {
		return "", fs.ErrInvalid
	}
	return target, nil
}

// resolve follows links from p to the path they end at, which may lie
// outside the copy; p itself when it is not a link or the links loop.
func (t *tree) resolve(p string) string {
	cur := p
	for range 16 {
		target, ok := t.links[cur]
		if !ok {
			return cur
		}
		cur = resolve(path.Dir(cur), target)
	}
	return p
}

// read returns a file's text, following links within the copy.
func (t *tree) read(p string) (string, error) {
	cur := p
	for range 16 {
		if data, ok := t.files[cur]; ok {
			return string(data), nil
		}
		target, ok := t.links[cur]
		if !ok {
			break
		}
		cur = resolve(path.Dir(cur), target)
	}
	return "", errNotInTree
}
