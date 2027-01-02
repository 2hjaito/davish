// Package portable moves a user's Davish setup between machines through one
// encrypted file (ADR 0041): which servers exist, how they are grouped, and
// a few appearance settings. It never carries a password, a passphrase or a
// private key, and a file it reads is treated as untrusted: every field is
// checked again before it reaches the store.
//
// The record shape (id, updatedAt, version, deleted) is the one sync will
// use later, so a file and a sync batch describe servers the same way.
package portable

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"davish/internal/store"
)

const (
	// Format names the plaintext inside the vault.
	Format = "davish-export"
	// Version is the bundle version this code writes and reads.
	Version = 1

	maxServers       = 5000
	maxSettings      = 200
	maxSettingLength = 64 << 10
)

// Errors Decode returns.
var (
	// ErrFormat: the data is not a Davish export.
	ErrFormat = errors.New("portable: not a davish export")
	// ErrNewer: the file comes from a newer Davish.
	ErrNewer = errors.New("portable: file is from a newer version")
	// ErrTooMany: more records than the importer accepts.
	ErrTooMany = errors.New("portable: too many records")
)

// Record is one server as it travels. Fields that only make sense on one
// machine are left out on purpose: ProxyTrust (a command from a file is never
// the user's to run), ControlPath (a socket on the old machine) and Distro
// (found again on connect). KeyPath is only a path, never the key.
type Record struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Host         string           `json:"host"`
	Port         int              `json:"port"`
	User         string           `json:"user"`
	Auth         store.AuthMethod `json:"auth"`
	KeyPath      string           `json:"keyPath,omitempty"`
	Color        string           `json:"color,omitempty"`
	Tag          string           `json:"tag,omitempty"`
	Group        string           `json:"group,omitempty"`
	JumpID       string           `json:"jumpID,omitempty"`
	ProxyCommand string           `json:"proxyCommand,omitempty"`
	// Protocol is "" or "ssh" for a full login, "sftp" for SFTP only.
	// Empty is what a server saved before the field existed carries.
	Protocol store.Protocol `json:"protocol,omitempty"`
	// Domain is the Windows domain of an RDP login. Not a secret.
	Domain string `json:"domain,omitempty"`
	// Kind is "wsl" for a distribution of the receiving computer, which is
	// only meaningful on Windows; empty is an SSH host, as before.
	Kind store.Kind `json:"kind,omitempty"`
	// WSLDistro is the distribution's name, for kind wsl.
	WSLDistro string `json:"wslDistro,omitempty"`
	// Notes is the user's own text about the server.
	Notes     string `json:"notes,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Version   int    `json:"version,omitempty"`
	// Deleted marks a tombstone. Export never writes one; sync will.
	Deleted bool `json:"deleted,omitempty"`
}

// Bundle is the plaintext of a .davish file.
type Bundle struct {
	Format     string                     `json:"format"`
	Version    int                        `json:"version"`
	ExportedAt string                     `json:"exportedAt"`
	Servers    []Record                   `json:"servers"`
	Settings   map[string]json.RawMessage `json:"settings,omitempty"`
}

// settingKeys are the settings that travel: looks and editing habits. Anything
// that protects the app (lock, sudo prompt), starts it or follows the
// hardware (GPU) stays on its machine, and a file must not be able to switch
// those off.
var settingKeys = []string{
	"theme", "wallpaperDim", "wallpaperAccent", "outlineFill", "monoFont", "systemMonoFont",
	"windowDrag", "filesShowHidden", "filesFolderSizes",
	"dockTransparent", "dockSize", "dockPosition", "dockAutohide", "serverRail", "serverRailSide", "serverRailY", "dockServerTile",
	"terminalScheme", "terminalFont", "terminalFontSize", "terminalScrollback",
	"terminalCursor", "terminalBlink", "terminalAbbrev", "terminalSolid",
	"editorWrap", "editorWhitespace", "editorLineNumbers", "editorIndent",
	"editorFontSize", "editorBackup",
}

// Travels reports whether a setting key is carried in a file.
func Travels(key string) bool { return slices.Contains(settingKeys, key) }

// SettingsKey is the entry of settings.json that holds the appearance and
// habit preferences as one object, written by the frontend's settings store.
// The keys settingKeys lists are fields of that object.
const SettingsKey = "settings"

// TravellingSettings picks, from settings.json as Settings.All returns it, the
// fields of the SettingsKey object that travel, each as compact JSON text. A
// missing or damaged object gives none.
func TravellingSettings(all map[string]string) map[string]json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(all[SettingsKey]), &obj) != nil {
		return nil
	}
	out := map[string]json.RawMessage{}
	for _, k := range settingKeys {
		if v, ok := obj[k]; ok && len(v) <= maxSettingLength && json.Valid(v) {
			out[k] = v
		}
	}
	return out
}

// RecordOf turns a saved server into its travelling form.
func RecordOf(s store.Server) Record {
	return Record{
		ID: s.ID, Name: s.Name, Host: s.Host, Port: s.Port, User: s.User,
		Auth: s.Auth, KeyPath: s.KeyPath, Color: s.Color, Tag: s.Tag,
		Group: s.Group, JumpID: s.JumpID, ProxyCommand: s.ProxyCommand,
		Protocol:  s.Protocol,
		Domain:    s.Domain,
		Kind:      s.Kind,
		WSLDistro: s.WSLDistro,
		Notes:     s.Notes,
		UpdatedAt: s.UpdatedAt, Version: s.Version,
	}
}

// Build collects what the user has into a bundle. settings holds JSON text by
// key, as Settings.All returns it; the ones that travel are fields of its
// SettingsKey object.
func Build(servers []store.Server, settings map[string]string, now time.Time) Bundle {
	b := Bundle{
		Format:     Format,
		Version:    Version,
		ExportedAt: now.UTC().Format(time.RFC3339),
		Servers:    make([]Record, 0, len(servers)),
	}
	for _, s := range servers {
		b.Servers = append(b.Servers, RecordOf(s))
	}
	if picked := TravellingSettings(settings); len(picked) > 0 {
		b.Settings = picked
	}
	return b
}

// Encode is the plaintext to hand to the vault.
func Encode(b Bundle) ([]byte, error) {
	out, err := json.Marshal(b)
	if err != nil {
		return nil, fmt.Errorf("portable: encode: %w", err)
	}
	return out, nil
}

// Decode reads the plaintext of a file. Unknown fields are ignored, so a
// later version that only adds fields still opens; a later version that
// changes meaning bumps Version and is refused with ErrNewer.
func Decode(data []byte) (Bundle, error) {
	var b Bundle
	if err := json.Unmarshal(data, &b); err != nil || b.Format != Format {
		return Bundle{}, ErrFormat
	}
	if b.Version > Version {
		return Bundle{}, ErrNewer
	}
	if b.Version < 1 {
		return Bundle{}, ErrFormat
	}
	if len(b.Servers) > maxServers || len(b.Settings) > maxSettings {
		return Bundle{}, ErrTooMany
	}
	return b, nil
}
