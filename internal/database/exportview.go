package database

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"davish/internal/apperr"
)

// exportPreviewMax is how much of an exported file the preview shows.
const exportPreviewMax = 512 << 10

// ExportPreview is the start of a file an export wrote.
type ExportPreview struct {
	Text string `json:"text"`
	// Truncated is set when the file is longer than Text.
	Truncated bool  `json:"truncated,omitempty"`
	Bytes     int64 `json:"bytes"`
}

// exportedFile opens path if an export in this run wrote it, and it is still
// the regular file found at that name: never a link put there since.
func (s *Service) exportedFile(path string) (*os.File, os.FileInfo, error) {
	clean := filepath.Clean(path)
	s.mu.Lock()
	ok := s.exported[clean]
	s.mu.Unlock()
	if !ok {
		return nil, nil, apperr.New(apperr.InvalidInput, "not a file this export wrote")
	}
	before, err := os.Lstat(clean)
	if err != nil {
		return nil, nil, apperr.Wrap(apperr.NotFound, "the exported file is gone", err)
	}
	if !before.Mode().IsRegular() {
		return nil, nil, apperr.New(apperr.InvalidInput, "the exported file was replaced")
	}
	f, err := os.Open(clean) //nolint:gosec // a path this service wrote, checked below
	if err != nil {
		return nil, nil, apperr.Wrap(apperr.Internal, "cannot open the exported file", err)
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(before, info) {
		f.Close() //nolint:errcheck,gosec // read-only
		return nil, nil, apperr.New(apperr.InvalidInput, "the exported file was replaced")
	}
	return f, info, nil
}

// PreviewExport reads the start of a file an export wrote in this run.
func (s *Service) PreviewExport(path string) (ExportPreview, error) {
	f, info, err := s.exportedFile(path)
	if err != nil {
		return ExportPreview{}, err
	}
	defer f.Close() //nolint:errcheck // read-only
	buf, err := io.ReadAll(io.LimitReader(f, exportPreviewMax))
	if err != nil {
		return ExportPreview{}, apperr.Wrap(apperr.Internal, "cannot read the exported file", err)
	}
	truncated := info.Size() > int64(len(buf))
	if truncated {
		// Do not end in the middle of a character.
		for range utf8.UTFMax - 1 {
			if r, n := utf8.DecodeLastRune(buf); r != utf8.RuneError || n != 1 {
				break
			}
			buf = buf[:len(buf)-1]
		}
	}
	return ExportPreview{Text: string(buf), Truncated: truncated, Bytes: info.Size()}, nil
}

// UseReveal replaces how a file is shown, the system file manager by default.
func (s *Service) UseReveal(f func(ctx context.Context, path string) error) { s.reveal = f }

// RevealExport shows a file an export wrote in this run in Finder, Explorer
// or the Linux file manager.
func (s *Service) RevealExport(ctx context.Context, path string) error {
	f, _, err := s.exportedFile(path)
	if err != nil {
		return err
	}
	f.Close() //nolint:errcheck,gosec // only checked
	if err := s.reveal(ctx, filepath.Clean(path)); err != nil {
		return apperr.Wrap(apperr.Internal, "cannot open the file manager", err)
	}
	return nil
}
