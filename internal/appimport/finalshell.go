package appimport

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"davish/internal/apperr"
)

// FinalShell keeps its data in one folder: config.json at the top, and under
// conn/ a folder.json for each folder and an <id>_connect_config.json for
// each connection, at any depth. Records name their parent by id, so the
// tree comes from parent_id, not from where the files are. Passwords and the
// keys in config.json are never read.

// finalShellSSH is conection_type for SSH (sic); 101 is remote desktop.
const finalShellSSH = 100

// finalShellRoot is the parent_id of the top level.
const finalShellRoot = "root"

// finalShellSkipDirs hold history and caches with the same file shapes as
// live records.
var finalShellSkipDirs = map[string]bool{"backup": true, "deleted": true, "temp": true, "blur_image_cache": true}

// maxRecordFile bounds one record; FinalShell's are under a kilobyte.
const maxRecordFile = 256 << 10

// maxFinalShellSessions bounds the connections read, against a folder that
// is not FinalShell's.
const maxFinalShellSessions = 5000

// maxFolderDepth bounds a folder path, against a damaged file.
const maxFolderDepth = maxGroupDepth

type finalShellFolder struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
}

// finalShellHost lists only the fields read; the password is not one of
// them, so it is never decoded.
type finalShellHost struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Host        string      `json:"host"`
	Port        lenientInt  `json:"port"`
	User        string      `json:"user_name"`
	SecretKeyID string      `json:"secret_key_id"`
	ConnType    *lenientInt `json:"conection_type"`
	ParentID    string      `json:"parent_id"`
}

// lenientInt reads a number written as a number or as text; anything else
// is 0.
type lenientInt int

func (v *lenientInt) UnmarshalJSON(b []byte) error {
	n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(string(b)), `"`))
	if err != nil {
		n = 0
	}
	*v = lenientInt(n)
	return nil
}

// FinalShellDir is where FinalShell keeps its data on this computer, ""
// when it is not there. On Windows it lives where FinalShell was installed;
// only the installer's default is looked at.
func FinalShellDir(home string) string {
	var dirs []string
	switch runtime.GOOS {
	case "darwin":
		dirs = []string{filepath.Join(home, "Library", "FinalShell")}
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			dirs = append(dirs, filepath.Join(d, "finalshell"))
		}
	default:
		dirs = []string{filepath.Join(home, ".finalshell")}
	}
	for _, d := range dirs {
		if st, err := os.Stat(filepath.Join(d, "conn")); err == nil && st.IsDir() { //nolint:gosec // FinalShell's own folder under the home or LOCALAPPDATA
			return d
		}
	}
	return ""
}

// LoadFinalShell reads the connections in FinalShell's data folder dir. The
// user may also pick conn/ itself.
func LoadFinalShell(dir string) (Sessions, error) {
	out := Sessions{Path: dir, Sessions: []Session{}, Skipped: []Skipped{}}
	if dir == "" {
		return out, nil
	}
	root := filepath.Join(dir, "conn")
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		root = dir
	}
	folders := map[string]finalShellFolder{}
	var hosts []finalShellHost
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil
		}
		if e.IsDir() {
			if path != root && finalShellSkipDirs[strings.ToLower(e.Name())] {
				return filepath.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() {
			return nil
		}
		name := strings.ToLower(e.Name())
		isFolder, isHost := name == "folder.json", strings.HasSuffix(name, "_connect_config.json")
		if !isFolder && !isHost {
			return nil
		}
		if len(hosts) >= maxFinalShellSessions {
			return filepath.SkipAll
		}
		b, err := readRecord(path)
		if err != nil {
			return nil
		}
		if isFolder {
			var f finalShellFolder
			if json.Unmarshal(b, &f) == nil && f.ID != "" {
				if _, dup := folders[f.ID]; !dup {
					folders[f.ID] = f
				}
			}
			return nil
		}
		var h finalShellHost
		if json.Unmarshal(b, &h) != nil || h.ID == "" || seen[h.ID] {
			return nil
		}
		seen[h.ID] = true
		hosts = append(hosts, h)
		return nil
	})
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return out, nil
		}
		return out, apperr.Wrap(apperr.Internal, "read FinalShell's connections", err)
	}
	for _, h := range hosts {
		out.addFinalShell(h, finalShellPath(folders, h.ParentID))
	}
	return out, nil
}

// addFinalShell turns one record into a session or a skip.
func (out *Sessions) addFinalShell(h finalShellHost, group string) {
	name := cleanText(h.Name)
	host := strings.TrimSpace(h.Host)
	user := strings.TrimSpace(h.User)
	if at := strings.LastIndex(host, "@"); at >= 0 {
		if user == "" {
			user = host[:at]
		}
		host = host[at+1:]
	}
	label := name
	if label == "" {
		label = host
	}
	if h.ConnType != nil && int(*h.ConnType) != finalShellSSH {
		out.Skipped = append(out.Skipped, Skipped{Name: label, Reason: SkipProtocol})
		return
	}
	if host == "" {
		out.Skipped = append(out.Skipped, Skipped{Name: label, Reason: SkipNoHost})
		return
	}
	port := int(h.Port)
	if port < 1 || port > 65535 {
		port = 22
	}
	s := Session{ID: h.ID, Name: name, Group: group, Address: host, User: user, Port: port}
	if h.SecretKeyID != "" {
		// The key is in FinalShell's config.json, not in a file: Davish
		// tries the SSH agent and the keys in ~/.ssh instead.
		s.Notes = append(s.Notes, NoteKeyInApp)
	} else {
		s.Password = true
		s.Notes = append(s.Notes, NotePassword)
	}
	out.Sessions = append(out.Sessions, s)
}

// finalShellPath is the folder path above a record, top first, joined with
// " / ". A folder that is its own ancestor stops the climb.
func finalShellPath(folders map[string]finalShellFolder, id string) string {
	var names []string
	var ids []string
	for id != "" && id != finalShellRoot && len(ids) < maxFolderDepth {
		f, ok := folders[id]
		if !ok || slices.Contains(ids, id) {
			break
		}
		ids = append(ids, id)
		if n := cleanText(f.Name); n != "" {
			names = append(names, n)
		}
		id = f.ParentID
	}
	slices.Reverse(names)
	return strings.Join(names, " / ")
}

// readRecord reads a record file, refusing one too large to be a record.
func readRecord(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxRecordFile {
		return nil, errors.New("too large")
	}
	return os.ReadFile(path) //nolint:gosec // a file in the folder the user chose
}
