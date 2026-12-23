package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func exeIn(dir string) func() (string, error) {
	return func() (string, error) { return filepath.Join(dir, "Davish.exe"), nil }
}

func localAt(dir string) func() (string, error) {
	return func() (string, error) { return dir, nil }
}

func TestLocateUsesThePortableFolderNextToTheExecutable(t *testing.T) {
	t.Setenv("DAVISH_PROFILE", "")
	bin, local := t.TempDir(), t.TempDir()
	data := filepath.Join(bin, PortableFolder)
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, goos := range []string{"windows", "linux"} {
		loc, err := locate(goos, exeIn(bin), localAt(local))
		if err != nil || loc.Dir != data || !loc.Portable {
			t.Fatalf("%s: got %+v, %v; want %s, portable", goos, loc, err, data)
		}
	}
}

func TestLocateStaysLocalWithoutTheFolder(t *testing.T) {
	t.Setenv("DAVISH_PROFILE", "")
	bin, local := t.TempDir(), t.TempDir()
	// Other folders and a file with the folder's name do not count.
	if err := os.Mkdir(filepath.Join(bin, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, PortableFolder), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	loc, err := locate("windows", exeIn(bin), localAt(local))
	if err != nil || loc.Dir != local || loc.Portable {
		t.Fatalf("got %+v, %v; want %s, not portable", loc, err, local)
	}
}

func TestLocateIgnoresThePortableFolderOnMacOS(t *testing.T) {
	t.Setenv("DAVISH_PROFILE", "")
	bin, local := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(bin, PortableFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	loc, err := locate("darwin", exeIn(bin), localAt(local))
	if err != nil || loc.Dir != local || loc.Portable {
		t.Fatalf("got %+v, %v; want %s", loc, err, local)
	}
}

func TestLocateFollowsALinkToTheExecutable(t *testing.T) {
	t.Setenv("DAVISH_PROFILE", "")
	bin, links, local := t.TempDir(), t.TempDir(), t.TempDir()
	exe := filepath.Join(bin, "davish")
	if err := os.WriteFile(exe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(links, "davish")
	if err := os.Symlink(exe, link); err != nil {
		t.Skip("symlinks not available:", err)
	}
	data := filepath.Join(bin, PortableFolder)
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	loc, err := locate("linux", func() (string, error) { return link, nil }, localAt(local))
	want, _ := filepath.EvalSymlinks(data)
	got, _ := filepath.EvalSymlinks(loc.Dir)
	if err != nil || got != want || !loc.Portable {
		t.Fatalf("got %+v, %v; want %s", loc, err, data)
	}
}

func TestLocateKeepsProfilesApart(t *testing.T) {
	t.Setenv("DAVISH_PROFILE", "two")
	bin, local := t.TempDir(), t.TempDir()
	// The default profile's folder is not the "two" profile's.
	if err := os.Mkdir(filepath.Join(bin, PortableFolder), 0o700); err != nil {
		t.Fatal(err)
	}
	loc, err := locate("linux", exeIn(bin), localAt(local))
	if err != nil || loc.Portable {
		t.Fatalf("got %+v, %v; want the local folder", loc, err)
	}
	data := filepath.Join(bin, PortableFolder+"-two")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	loc, err = locate("linux", exeIn(bin), localAt(local))
	if err != nil || loc.Dir != data || !loc.Portable {
		t.Fatalf("got %+v, %v; want %s", loc, err, data)
	}
}

func TestLocateFallsBackWhenTheExecutableIsUnknown(t *testing.T) {
	local := t.TempDir()
	loc, err := locate("windows", func() (string, error) { return "", errors.New("no exe") }, localAt(local))
	if err != nil || loc.Dir != local || loc.Portable {
		t.Fatalf("got %+v, %v", loc, err)
	}
}
