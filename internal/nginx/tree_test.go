package nginx

import (
	"archive/tar"
	"bytes"
	"slices"
	"strings"
	"testing"
)

// entry is one member of a test archive: a file, a directory or a link.
type entry struct {
	name, body, link string
	dir              bool
}

// tarOf builds what docker cp prints for a copy to "-".
func tarOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Typeflag: tar.TypeReg, Size: int64(len(e.body))}
		switch {
		case e.dir:
			h.Typeflag, h.Mode, h.Size = tar.TypeDir, 0o755, 0
		case e.link != "":
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, e.link, 0
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := w.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTreeReadsACopy(t *testing.T) {
	tr := newTree()
	err := tr.add("/etc/nginx", tarOf(t,
		entry{name: "nginx/", dir: true},
		entry{name: "nginx/nginx.conf", body: "events {}\n"},
		entry{name: "nginx/conf.d/", dir: true},
		entry{name: "nginx/conf.d/app.conf", body: "server { listen 80; }\n"},
		entry{name: "nginx/conf.d/.hidden.conf", body: "x"},
		entry{name: "nginx/conf.d/old.conf~", body: "x"},
		entry{name: "nginx/conf.d/include/", dir: true},
		entry{name: "nginx/sites-available/a", body: "server { server_name a; }\n"},
		entry{name: "nginx/sites-enabled/a", link: "../sites-available/a"},
		entry{name: "nginx/sites-enabled/b", link: "/etc/nginx/sites-available/a"},
		entry{name: "nginx/modules", link: "/usr/lib/nginx/modules"},
	))
	if err != nil {
		t.Fatal(err)
	}

	if got := tr.names("/etc/nginx/conf.d"); !slices.Equal(got, []string{"app.conf"}) {
		t.Errorf("conf.d = %v", got)
	}
	if got := tr.names("/etc/nginx/sites-enabled"); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("sites-enabled = %v", got)
	}
	if got := tr.names("/etc/nginx/missing"); len(got) != 0 {
		t.Errorf("missing dir = %v", got)
	}

	for _, p := range []string{"/etc/nginx/sites-available/a", "/etc/nginx/sites-enabled/a", "/etc/nginx/sites-enabled/b"} {
		if text, err := tr.read(p); err != nil || !strings.Contains(text, "server_name a") {
			t.Errorf("read(%s) = %q, %v", p, text, err)
		}
	}
	if _, err := tr.read("/etc/nginx/modules"); err == nil {
		t.Error("a link out of the copy was read")
	}

	if link, err := tr.isLink("/etc/nginx/sites-enabled/a"); err != nil || !link {
		t.Errorf("isLink(sites-enabled/a) = %v, %v", link, err)
	}
	if link, err := tr.isLink("/etc/nginx/nginx.conf"); err != nil || link {
		t.Errorf("isLink(nginx.conf) = %v, %v", link, err)
	}
	if _, err := tr.isLink("/etc/nginx/nope"); err == nil {
		t.Error("isLink of a missing file succeeded")
	}
	if target, err := tr.readLink("/etc/nginx/sites-enabled/a"); err != nil || target != "../sites-available/a" {
		t.Errorf("readLink = %q, %v", target, err)
	}
	if got := tr.resolve("/etc/nginx/sites-enabled/b"); got != "/etc/nginx/sites-available/a" {
		t.Errorf("resolve(sites-enabled/b) = %s", got)
	}
	if got := tr.resolve("/etc/nginx/nginx.conf"); got != "/etc/nginx/nginx.conf" {
		t.Errorf("resolve(nginx.conf) = %s", got)
	}
}

// Some runtimes name the members from inside the copied folder: "./conf.d/x"
// rather than "nginx/conf.d/x".
func TestTreeReadsACopyWithoutItsFolderName(t *testing.T) {
	tr := newTree()
	if err := tr.add("/etc/nginx", tarOf(t,
		entry{name: "./", dir: true},
		entry{name: "./conf.d/app.conf", body: "server {}"},
	)); err != nil {
		t.Fatal(err)
	}
	if got := tr.names("/etc/nginx/conf.d"); !slices.Equal(got, []string{"app.conf"}) {
		t.Errorf("conf.d = %v", got)
	}
}

// A single file copied out ("docker cp c:/etc/nginx/nginx.conf -").
func TestTreeReadsOneFile(t *testing.T) {
	tr := newTree()
	if err := tr.add("/etc/nginx/nginx.conf", tarOf(t, entry{name: "nginx.conf", body: "events {}"})); err != nil {
		t.Fatal(err)
	}
	if text, err := tr.read("/etc/nginx/nginx.conf"); err != nil || text != "events {}" {
		t.Errorf("read = %q, %v", text, err)
	}
}

func TestTreeSkipsLargeFiles(t *testing.T) {
	tr := newTree()
	big := strings.Repeat("#", maxConfigFile+1)
	if err := tr.add("/etc/nginx", tarOf(t, entry{name: "nginx/conf.d/big.conf", body: big})); err != nil {
		t.Fatal(err)
	}
	if got := tr.names("/etc/nginx/conf.d"); !slices.Equal(got, []string{"big.conf"}) {
		t.Errorf("conf.d = %v", got)
	}
	if _, err := tr.read("/etc/nginx/conf.d/big.conf"); err == nil {
		t.Error("a file over the limit was read")
	}
}

func TestTreeRejectsNoArchive(t *testing.T) {
	if err := newTree().add("/etc/nginx", []byte("Error: not a tar")); err == nil {
		t.Error("garbage read as an archive")
	}
}

// Links that loop end, unread.
func TestTreeLinkLoop(t *testing.T) {
	tr := newTree()
	if err := tr.add("/etc/nginx", tarOf(t,
		entry{name: "nginx/a", link: "b"},
		entry{name: "nginx/b", link: "a"},
	)); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.read("/etc/nginx/a"); err == nil {
		t.Error("a link loop was read")
	}
}
