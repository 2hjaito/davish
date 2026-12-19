package link

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"davish/internal/store"
)

// Before linking writes to this computer's data, it copies servers.json and
// settings.json aside as "<file>.bak-<stamp>" (spec 3.2 principle 4), with
// "link.json.bak-<stamp>" naming the account and the joins, so a restore can
// give a joined server its saved password back under its old id. The last
// three backups are kept.

// The files a backup copies, and the one it adds.
const (
	serversFile  = "servers.json"
	settingsFile = "settings.json"
	linkFile     = "link.json"
	keepBackups  = 3
	stampLayout  = "20060102T150405Z"
)

// backupName is exactly the name of a backup file. Pruning removes nothing
// else: not the originals, not "servers.json.broken-…", not a stamp with
// anything after it.
var backupName = regexp.MustCompile(`^(servers|settings|link)\.json\.bak-(\d{8}T\d{6}Z)$`)

// backupLink is link.json.bak-<stamp>.
type backupLink struct {
	Account string            `json:"account"`
	Email   string            `json:"email,omitempty"`
	Joins   map[string]string `json:"joins,omitempty"`
}

// backup copies the two files aside under one stamp and prunes old backups.
// A file that does not exist (a computer with no servers yet) is skipped.
func backup(dir string, now time.Time, st State) (string, error) {
	stamp := now.UTC().Format(stampLayout)
	for _, name := range []string{serversFile, settingsFile} {
		data, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // a fixed file of the data folder
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("link: back up %s: %w", name, err)
		}
		if err := writeFile(dir, name+".bak-"+stamp, data); err != nil {
			return "", err
		}
	}
	if err := writeJSON(dir, linkFile+".bak-"+stamp, backupLink{Account: st.Account, Email: st.Email, Joins: st.Joins}); err != nil {
		return "", err
	}
	if err := prune(dir, keepBackups); err != nil {
		return "", err
	}
	return stamp, nil
}

// Backups lists the stamps of the backups in dir, newest first.
func Backups(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("link: list backups: %w", err)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if m := backupName.FindStringSubmatch(e.Name()); m != nil && e.Type().IsRegular() {
			seen[m[2]] = true
		}
	}
	stamps := make([]string, 0, len(seen))
	for s := range seen {
		stamps = append(stamps, s)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(stamps)))
	return stamps, nil
}

// prune removes the backup files of every stamp but the newest keep.
func prune(dir string, keep int) error {
	stamps, err := Backups(dir)
	if err != nil || len(stamps) <= keep {
		return err
	}
	old := stamps[keep:]
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("link: prune backups: %w", err)
	}
	var errs []error
	for _, e := range entries {
		m := backupName.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() || !slices.Contains(old, m[2]) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// RestorePlan is what restoring a backup would do to this computer only.
type RestorePlan struct {
	Stamp string `json:"stamp"`
	// Remove lists the servers here now that the backup does not hold,
	// typically the ones linking added; restoring removes them, with the
	// passwords saved for them (HasSecrets).
	Remove []RestoreItem `json:"remove"`
	// Add lists the servers of the backup that are not here now, typically
	// the local side of a join; Change those that differ.
	Add    []RestoreItem `json:"add"`
	Change []RestoreItem `json:"change"`
	// Settings lists the keys of settings.json whose value changes.
	Settings    []string `json:"settings"`
	Fingerprint string   `json:"fingerprint"`

	servers  []store.Server
	settings map[string]string
	hasSet   bool
	remove   []string
	joins    map[string]string
}

// RestoreItem is one server of a RestorePlan.
type RestoreItem struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	HasSecrets bool   `json:"hasSecrets,omitempty"`
}

// ErrNoBackup is returned when no backup has that stamp.
var ErrNoBackup = errors.New("link: no such backup")

// ErrChanged is returned when what would happen differs from what was
// shown; nothing was written. Show the new plan.
var ErrChanged = errors.New("link: changed since it was shown")

var stampShape = regexp.MustCompile(`^\d{8}T\d{6}Z$`)

// PlanRestore works out what restoring the backup stamp would change.
func PlanRestore(ctx context.Context, dir string, st *store.Store, set *store.Settings, sec *store.Secrets, stamp string) (RestorePlan, error) {
	if !stampShape.MatchString(stamp) {
		return RestorePlan{}, ErrNoBackup
	}
	// Empty lists, not nil: the page reads each one's length.
	p := RestorePlan{Stamp: stamp, Remove: []RestoreItem{}, Add: []RestoreItem{},
		Change: []RestoreItem{}, Settings: []string{}}
	var bl backupLink
	if err := readJSON(dir, linkFile+".bak-"+stamp, &bl); err != nil {
		return RestorePlan{}, err
	}
	p.joins = bl.Joins
	var f struct {
		Servers []store.Server `json:"servers"`
	}
	srvData, srvErr := os.ReadFile(filepath.Join(dir, serversFile+".bak-"+stamp))  //nolint:gosec // a backup of the data folder
	setData, setErr := os.ReadFile(filepath.Join(dir, settingsFile+".bak-"+stamp)) //nolint:gosec // a backup of the data folder
	if errors.Is(srvErr, fs.ErrNotExist) && errors.Is(setErr, fs.ErrNotExist) {
		if _, err := os.Stat(filepath.Join(dir, linkFile+".bak-"+stamp)); err != nil {
			return RestorePlan{}, ErrNoBackup
		}
	}
	switch {
	case srvErr == nil:
		if err := json.Unmarshal(srvData, &f); err != nil {
			return RestorePlan{}, fmt.Errorf("link: the backup's servers.json is damaged: %w", err)
		}
	case !errors.Is(srvErr, fs.ErrNotExist):
		return RestorePlan{}, fmt.Errorf("link: read backup: %w", srvErr)
	}
	p.servers = f.Servers
	switch {
	case setErr == nil:
		var layout struct {
			UI map[string]json.RawMessage `json:"ui"`
		}
		if err := json.Unmarshal(setData, &layout); err != nil {
			return RestorePlan{}, fmt.Errorf("link: the backup's settings.json is damaged: %w", err)
		}
		p.settings = map[string]string{}
		for k, v := range layout.UI {
			p.settings[k] = compact(v)
		}
		p.hasSet = true
	case !errors.Is(setErr, fs.ErrNotExist):
		return RestorePlan{}, fmt.Errorf("link: read backup: %w", setErr)
	}

	cur, err := st.Servers(ctx)
	if err != nil {
		return RestorePlan{}, err
	}
	inBackup := map[string]store.Server{}
	for _, s := range p.servers {
		inBackup[s.ID] = s
	}
	now := map[string]store.Server{}
	for _, s := range cur {
		now[s.ID] = s
		b, ok := inBackup[s.ID]
		switch {
		case !ok:
			pw, pp, _ := sec.Saved(s.ID)
			has, _ := sec.Has(s.ID, store.SecretMongo)
			p.Remove = append(p.Remove, RestoreItem{ID: s.ID, Name: s.Name, Host: s.Host, HasSecrets: pw || pp || has})
			p.remove = append(p.remove, s.ID)
		case !sameServer(b, s):
			p.Change = append(p.Change, RestoreItem{ID: s.ID, Name: b.Name, Host: b.Host})
		}
	}
	for _, s := range p.servers {
		if _, ok := now[s.ID]; !ok {
			p.Add = append(p.Add, RestoreItem{ID: s.ID, Name: s.Name, Host: s.Host})
		}
	}
	if p.hasSet {
		curSet, err := set.All()
		if err != nil {
			return RestorePlan{}, err
		}
		for k, v := range p.settings {
			if curSet[k] != v {
				p.Settings = append(p.Settings, k)
			}
		}
		for k := range curSet {
			if _, ok := p.settings[k]; !ok {
				p.Settings = append(p.Settings, k)
			}
		}
		sort.Strings(p.Settings)
	}
	p.Fingerprint = p.fingerprint()
	return p, nil
}

func sameServer(a, b store.Server) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// compact is a value of settings.json as Settings.All hands it out.
func compact(v json.RawMessage) string {
	var buf bytes.Buffer
	if err := json.Compact(&buf, v); err != nil {
		return string(v)
	}
	return buf.String()
}

func (p RestorePlan) fingerprint() string {
	var lines []string
	for _, it := range p.Remove {
		lines = append(lines, "r:"+it.ID)
	}
	for _, it := range p.Add {
		lines = append(lines, "a:"+it.ID)
	}
	for _, it := range p.Change {
		lines = append(lines, "c:"+it.ID)
	}
	for _, k := range p.Settings {
		lines = append(lines, "s:"+k)
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(p.Stamp + "\n" + strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// Restore puts the backup stamp back on this computer, if what it would do is
// still what the person saw (fingerprint). It changes nothing in the account.
//
// A server joined at that link gets its saved passwords back under its old
// id first (copied, never moved), since the backup knows only the old id.
// Then the servers and settings.json become the backup's. A server removed
// by the restore loses its saved passwords, as the plan lists.
func Restore(ctx context.Context, dir string, st *store.Store, set *store.Settings, sec *store.Secrets, stamp, fingerprint string) (RestorePlan, error) {
	p, err := PlanRestore(ctx, dir, st, set, sec, stamp)
	if err != nil {
		return RestorePlan{}, err
	}
	if p.Fingerprint != fingerprint {
		return RestorePlan{}, ErrChanged
	}
	for old, target := range p.joins {
		if _, err := copySecrets(sec, target, old); err != nil {
			return RestorePlan{}, err
		}
	}
	if err := st.ApplyImport(ctx, p.servers, p.remove); err != nil {
		return RestorePlan{}, err
	}
	if p.hasSet {
		if err := set.Replace(p.settings); err != nil {
			return RestorePlan{}, err
		}
	}
	return p, nil
}
