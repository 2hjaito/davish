// Package keybindings keeps keybindings.json, the file where a person
// changes keyboard shortcuts. It lives beside settings.json and is edited by
// hand, so this package only checks that the text is a JSON list and says
// where it is not; what each entry means is decided by the frontend.
package keybindings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"davish/internal/apperr"
)

const (
	file = "keybindings.json"
	// MaxBytes bounds what is read and written. A list of shortcuts is a few
	// kilobytes; this leaves room for comments-by-habit and long lists.
	MaxBytes = 256 << 10
)

// File is the keybindings file as the editor shows it.
type File struct {
	Text   string       `json:"text"`
	Exists bool         `json:"exists"`
	Error  *SyntaxError `json:"error"`
}

// SyntaxError says where the text stops being a JSON list. Line and Column
// are 1-based; Column counts bytes.
type SyntaxError struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

// Store holds keybindings.json in dir.
type Store struct {
	dir string
	mu  sync.Mutex
}

// New returns a Store that keeps its file in dir.
func New(dir string) *Store { return &Store{dir: dir} }

func (s *Store) path() string { return filepath.Join(s.dir, file) }

// Load reads the file. A missing file is not an error; text that is not a
// JSON list comes back in File.Error so the editor can point at it.
func (s *Store) Load() (File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return File{}, nil
	}
	if err != nil {
		return File{}, fmt.Errorf("read %s: %w", file, err)
	}
	if len(raw) > MaxBytes {
		return File{}, apperr.New(apperr.InvalidInput, "keybindings.json is too large")
	}
	return File{Text: string(raw), Exists: true, Error: check(raw)}, nil
}

// Save stores text after checking that it is a JSON list.
func (s *Store) Save(text string) error {
	if len(text) > MaxBytes {
		return apperr.New(apperr.InvalidInput, "keybindings.json is too large")
	}
	if e := check([]byte(text)); e != nil {
		return apperr.New(apperr.InvalidInput,
			fmt.Sprintf("keybindings.json line %d, column %d: %s", e.Line, e.Column, e.Message))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeAtomic(s.dir, file, []byte(text))
}

// Ensure creates the file with an empty list when it is missing and returns
// its path, so it can be shown in the file manager.
func (s *Store) Ensure() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := filepath.Abs(s.path())
	if err != nil {
		return "", fmt.Errorf("locate %s: %w", file, err)
	}
	if _, err := os.Stat(p); err == nil {
		return p, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("stat %s: %w", file, err)
	}
	if err := writeAtomic(s.dir, file, []byte("[]\n")); err != nil {
		return "", err
	}
	return p, nil
}

// check returns nil when data is a JSON list, else where it is not.
func check(data []byte) *SyntaxError {
	var items []json.RawMessage
	err := json.Unmarshal(data, &items)
	// A top-level null unmarshals into a nil slice without error; it is not a list.
	if err == nil && items != nil {
		return nil
	}
	var syn *json.SyntaxError
	if err != nil && errors.As(err, &syn) {
		// Offset counts the bytes read, so the offending byte is the one
		// before it; at the end of input there is none, and the position is
		// just past the last byte.
		idx := int(syn.Offset) - 1
		if syn.Error() == "unexpected end of JSON input" || idx < 0 || idx >= len(data) {
			idx = len(data)
		}
		line, col := position(data, idx)
		return &SyntaxError{Line: line, Column: col, Message: syn.Error()}
	}
	// Valid JSON of another shape: point at where the value starts.
	idx := len(data) - len(bytes.TrimLeft(data, " \t\r\n"))
	line, col := position(data, idx)
	return &SyntaxError{Line: line, Column: col, Message: "keybindings.json must hold a list of shortcuts, written between [ and ]"}
}

// position turns a byte index into a 1-based line and column.
func position(data []byte, idx int) (line, col int) {
	before := data[:idx]
	line = bytes.Count(before, []byte{'\n'}) + 1
	col = idx - bytes.LastIndexByte(before, '\n')
	return line, col
}

func writeAtomic(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, name+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp %s: %w", name, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}
