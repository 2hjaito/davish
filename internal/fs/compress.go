package fs

import (
	"context"
	"errors"
	"os"
	"path"
	"strconv"

	"github.com/pkg/sftp"

	"davish/internal/apperr"
	"davish/internal/shellx"
)

// Archive formats. GZ is a gzipped tar, which works for folders as well as
// files and is what people mean by a .gz of a folder.
const (
	FormatZip   = "zip"
	FormatTarGz = "tar.gz"
	FormatTar   = "tar"
)

// CompressPlan is what compressing will run, shown before it starts.
type CompressPlan struct {
	// Output is the archive's path, next to the source, never an existing name.
	Output  string `json:"output"`
	Command string `json:"command"`
	// Sudo runs the same archiver with sudo, for a terminal when the
	// folder is not writable.
	Sudo string `json:"sudo"`
}

// ArchiveName is the archive of several items, as Finder names it.
const ArchiveName = "Archive"

// PlanCompress describes how p would be archived as format.
func (s *Service) PlanCompress(ctx context.Context, serverID, p, format string) (CompressPlan, error) {
	return s.PlanCompressMany(ctx, serverID, []string{p}, format)
}

// PlanCompressMany describes how paths, all in one folder, would go into
// one archive as format. One path names the archive after it; several
// name it "Archive". Only the paths given go in, never their siblings.
func (s *Service) PlanCompressMany(_ context.Context, serverID string, paths []string, format string) (CompressPlan, error) {
	dir, names, err := sameFolder(paths)
	if err != nil {
		return CompressPlan{}, err
	}
	sc, err := s.conns.SFTP(serverID)
	if err != nil {
		return CompressPlan{}, err
	}
	for _, p := range paths {
		if _, err := sc.Lstat(p); err != nil {
			return CompressPlan{}, mapErr("compress", err)
		}
	}
	base := ArchiveName
	if len(names) == 1 {
		base = names[0]
	}
	out, err := freeArchiveName(sc, dir, base, format)
	if err != nil {
		return CompressPlan{}, err
	}
	cmd, err := compressCommand(format, out, names...)
	if err != nil {
		return CompressPlan{}, err
	}
	return CompressPlan{
		Output:  path.Join(dir, out),
		Command: shellx.InDir(dir, cmd),
		Sudo:    shellx.InDir(dir, shellx.Cmd("sudo", cmd.Args()...)),
	}, nil
}

// sameFolder checks paths and splits them into their one folder and names.
func sameFolder(paths []string) (string, []string, error) {
	if len(paths) == 0 {
		return "", nil, apperr.New(apperr.InvalidInput, "nothing to archive")
	}
	dir := ""
	names := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, p := range paths {
		if err := CheckPath(p); err != nil {
			return "", nil, err
		}
		if p == "/" {
			return "", nil, apperr.New(apperr.InvalidInput, "cannot archive the root directory")
		}
		d, name := path.Dir(p), path.Base(p)
		if dir == "" {
			dir = d
		} else if d != dir {
			return "", nil, apperr.New(apperr.InvalidInput, "items to archive must be in one folder")
		}
		if seen[name] {
			return "", nil, apperr.New(apperr.InvalidInput, "an item is listed twice")
		}
		seen[name] = true
		names = append(names, name)
	}
	return dir, names, nil
}

func compressCommand(format, out string, names ...string) (shellx.Command, error) {
	if len(names) == 0 {
		return shellx.Command{}, apperr.New(apperr.InvalidInput, "nothing to archive")
	}
	switch format {
	case FormatZip:
		// -y keeps links as links instead of copying what they point to.
		return shellx.Cmd("zip", append([]string{"-r", "-q", "-y", out, "--"}, names...)...), nil
	case FormatTarGz:
		return shellx.Cmd("tar", append([]string{"-czf", out, "--"}, names...)...), nil
	case FormatTar:
		return shellx.Cmd("tar", append([]string{"-cf", out, "--"}, names...)...), nil
	}
	return shellx.Command{}, apperr.New(apperr.InvalidInput, "unknown archive format")
}

// freeArchiveName returns "name.ext", or "name (n).ext" when taken.
func freeArchiveName(sc *sftp.Client, dir, name, format string) (string, error) {
	for n := 0; n < 1000; n++ {
		candidate := name
		if n > 0 {
			candidate += " (" + strconv.Itoa(n) + ")"
		}
		candidate += "." + format
		_, err := sc.Lstat(path.Join(dir, candidate))
		if errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", mapErr("compress", err)
		}
	}
	return "", apperr.New(apperr.FSExists, "no free archive name left")
}

// Compress runs command, which must be the one PlanCompress returned for
// the same path and format. It fails with FS_STALE when the plan no
// longer holds, for instance when the archive name was taken meanwhile.
func (s *Service) Compress(ctx context.Context, serverID, p, format, command string) (CompressPlan, error) {
	return s.CompressMany(ctx, serverID, []string{p}, format, command)
}

// CompressMany runs command, which must be the one PlanCompressMany
// returned for the same paths and format.
func (s *Service) CompressMany(ctx context.Context, serverID string, paths []string, format, command string) (CompressPlan, error) {
	plan, err := s.PlanCompressMany(ctx, serverID, paths, format)
	if err != nil {
		return CompressPlan{}, err
	}
	if plan.Command != command {
		return CompressPlan{}, apperr.New(apperr.FSStale, "the archive plan changed")
	}
	s.log.Info("compress", "server", serverID, "app", "files", "op", "compress", "items", len(paths))
	if err := s.shell(ctx, serverID, command); err != nil {
		// Do not leave a half-written archive behind.
		if sc, serr := s.conns.SFTP(serverID); serr == nil {
			sc.Remove(plan.Output) //nolint:errcheck,gosec // best effort cleanup
		}
		return CompressPlan{}, err
	}
	return plan, nil
}
