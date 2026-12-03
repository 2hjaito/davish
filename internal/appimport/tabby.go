package appimport

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"davish/internal/apperr"
)

// maxTabbyFile bounds the config read; a real one is a few hundred KB.
const maxTabbyFile = 4 << 20

// maxGroupDepth bounds the walk up Tabby's nested groups.
const maxGroupDepth = 16

// TabbyConfigPath is the first Tabby config.yaml that exists on this
// computer, "" when there is none.
func TabbyConfigPath(home string) string {
	for _, p := range tabbyCandidates(runtime.GOOS, home, os.Getenv) {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// tabbyCandidates lists where Tabby keeps config.yaml: the folder in
// TABBY_CONFIG_DIRECTORY when that is set, else the system's usual place.
func tabbyCandidates(goos, home string, getenv func(string) string) []string {
	if dir := getenv("TABBY_CONFIG_DIRECTORY"); dir != "" {
		return []string{filepath.Join(dir, "config.yaml")}
	}
	switch goos {
	case "darwin":
		return []string{filepath.Join(home, "Library", "Application Support", "tabby", "config.yaml")}
	case "windows":
		appData := getenv("APPDATA")
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return []string{filepath.Join(appData, "tabby", "config.yaml")}
	}
	cfg := getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(home, ".config")
	}
	return []string{filepath.Join(cfg, "tabby", "config.yaml")}
}

// tabbyOptions are the profile options Davish reads. Each is a yaml.Node: a
// key that is present, even as null, has a Kind, a missing one has none,
// which the merge needs to tell them apart. There is no field for the
// password, so it is never decoded.
type tabbyOptions struct {
	Host           yaml.Node `yaml:"host"`
	Port           yaml.Node `yaml:"port"`
	User           yaml.Node `yaml:"user"`
	Auth           yaml.Node `yaml:"auth"`
	PrivateKeys    yaml.Node `yaml:"privateKeys"`
	JumpHost       yaml.Node `yaml:"jumpHost"`
	ProxyCommand   yaml.Node `yaml:"proxyCommand"`
	SocksProxyHost yaml.Node `yaml:"socksProxyHost"`
	HTTPProxyHost  yaml.Node `yaml:"httpProxyHost"`
	ForwardedPorts yaml.Node `yaml:"forwardedPorts"`
}

// tabbySSHDefaults is the "defaults: ssh: options:" shape of a group and of
// the top-level profileDefaults.
type tabbySSHDefaults struct {
	SSH struct {
		Options tabbyOptions `yaml:"options"`
	} `yaml:"ssh"`
}

type tabbyGroup struct {
	ID       string           `yaml:"id"`
	Name     string           `yaml:"name"`
	ParentID string           `yaml:"parentGroupId"`
	Defaults tabbySSHDefaults `yaml:"defaults"`
}

type tabbyProfile struct {
	ID         string       `yaml:"id"`
	Type       string       `yaml:"type"`
	Name       string       `yaml:"name"`
	Group      string       `yaml:"group"`
	IsTemplate bool         `yaml:"isTemplate"`
	IsBuiltin  bool         `yaml:"isBuiltin"`
	Options    tabbyOptions `yaml:"options"`
}

type tabbyFile struct {
	Version         yaml.Node        `yaml:"version"`
	Encrypted       yaml.Node        `yaml:"encrypted"`
	SSH             yaml.Node        `yaml:"ssh"`
	ProfileDefaults tabbySSHDefaults `yaml:"profileDefaults"`
	Groups          []tabbyGroup     `yaml:"groups"`
	Profiles        []tabbyProfile   `yaml:"profiles"`
}

// LoadTabby reads the SSH profiles of the Tabby config at path; "" gives
// none. Passwords are never read: Tabby keeps them in the system keychain.
func LoadTabby(path string) (Sessions, error) {
	if path == "" {
		return Sessions{}, nil
	}
	f, err := os.Open(path) //nolint:gosec // a file the user chose to import
	if err != nil {
		return Sessions{}, apperr.Wrap(apperr.NotFound, "cannot open the Tabby config", err)
	}
	defer f.Close() //nolint:errcheck // read-only
	st, err := f.Stat()
	if err != nil {
		return Sessions{}, apperr.Wrap(apperr.NotFound, "cannot open the Tabby config", err)
	}
	if st.IsDir() {
		return Sessions{}, apperr.New(apperr.InvalidInput, "choose the Tabby config file, not its folder")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxTabbyFile+1))
	if err != nil {
		return Sessions{}, apperr.Wrap(apperr.Internal, "cannot read the Tabby config", err)
	}
	if len(data) > maxTabbyFile {
		return Sessions{}, apperr.New(apperr.InvalidInput, "the Tabby config is larger than 4 MB")
	}
	var cfg tabbyFile
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&cfg); err != nil {
		return Sessions{}, apperr.New(apperr.ImportFormatUnknown, "this is not a Tabby config file")
	}
	if nodeBool(cfg.Encrypted) {
		return Sessions{}, apperr.New(apperr.ImportConfigEncrypted, "the Tabby config is encrypted")
	}
	if v, ok := nodeInt(&cfg.Version); (ok && v < 3) || hasKey(cfg.SSH, "connections") {
		return Sessions{}, apperr.New(apperr.ImportConfigOld, "the Tabby config is from an old version")
	}
	return tabbySessions(path, cfg), nil
}

func tabbySessions(path string, cfg tabbyFile) Sessions {
	out := Sessions{Path: path, Sessions: []Session{}, Skipped: []Skipped{}}
	groups := make(map[string]tabbyGroup, len(cfg.Groups))
	for _, g := range cfg.Groups {
		if _, dup := groups[g.ID]; !dup {
			groups[g.ID] = g
		}
	}
	for i, p := range cfg.Profiles {
		if p.IsTemplate || p.IsBuiltin {
			continue
		}
		if p.Type != "ssh" {
			out.Skipped = append(out.Skipped, Skipped{Name: p.Name, Reason: SkipProtocol})
			continue
		}
		layers := []*tabbyOptions{&cfg.ProfileDefaults.SSH.Options}
		g, inGroup := groups[p.Group]
		if inGroup {
			layers = append(layers, &g.Defaults.SSH.Options)
		}
		layers = append(layers, &p.Options)

		host := strings.TrimSpace(nodeString(pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.Host })))
		if host == "" {
			out.Skipped = append(out.Skipped, Skipped{Name: p.Name, Reason: SkipNoHost})
			continue
		}
		s := Session{ID: p.ID, Name: p.Name, Address: host, Port: 22}
		if s.ID == "" {
			s.ID = "tabby-" + strconv.Itoa(i)
		}
		if n, ok := nodeInt(pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.Port })); ok && n != 0 {
			s.Port = n
		}
		if u := pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.User }); u.Kind == 0 {
			s.User = "root"
		} else {
			s.User = nodeString(u)
		}
		if name, ok := strings.CutPrefix(s.User, "$"); ok {
			s.User = os.Getenv(name)
		}
		switch {
		case inGroup:
			s.Group = tabbyGroupPath(g, groups)
		case p.Group != "":
			s.Group = FolderPath([]string{p.Group})
		}
		auth := nodeString(pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.Auth }))
		switch auth {
		case "password":
			s.Password = true
			s.Notes = append(s.Notes, NotePassword)
		case "agent":
		default:
			tabbyKeys(&s, pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.PrivateKeys }))
		}
		if j := nodeString(pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.JumpHost })); j != "" {
			s.Jump = []string{j}
		}
		s.ProxyCommand = nodeString(pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.ProxyCommand }))
		if nodeString(pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.SocksProxyHost })) != "" ||
			nodeString(pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.HTTPProxyHost })) != "" {
			s.Notes = append(s.Notes, NoteProxy)
		}
		if fp := pick(layers, func(o *tabbyOptions) *yaml.Node { return &o.ForwardedPorts }); fp.Kind == yaml.SequenceNode && len(fp.Content) > 0 {
			s.Notes = append(s.Notes, NoteTunnel)
		}
		out.Sessions = append(out.Sessions, s)
	}
	return out
}

// tabbyKeys sets the key file of s from Tabby's privateKeys, and the notes
// for what cannot be carried over.
func tabbyKeys(s *Session, keys *yaml.Node) {
	var entries []string
	if keys.Kind != 0 {
		_ = keys.Decode(&entries) // a list of something else: no keys
	}
	entries = slices.DeleteFunc(entries, func(e string) bool { return strings.TrimSpace(e) == "" })
	inApp := false
	for _, e := range entries {
		path, vault := tabbyKey(e, s.Address, s.User)
		if vault {
			inApp = true
			continue
		}
		if s.KeyFile == "" {
			s.KeyFile = path
		}
	}
	switch {
	case s.KeyFile != "":
		if !fileExists(s.KeyFile) {
			s.Notes = append(s.Notes, NoteKeyMissing)
		}
		if len(entries) > 1 {
			s.Notes = append(s.Notes, NoteMoreKeys)
		}
	case inApp:
		s.Notes = append(s.Notes, NoteKeyInApp)
	}
}

// fileExists checks a key path as written, with "~/" meaning home.
func fileExists(p string) bool {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		p = filepath.Join(home, rest)
	}
	_, err := os.Stat(p)
	return err == nil
}

// tabbyKey turns one privateKeys entry into a file path, with the first %h
// and %r replaced by host and user as Tabby does; inApp is set for a key
// kept in Tabby's vault. A file:// prefix is cut off without decoding:
// Tabby writes Windows paths into it as they are.
func tabbyKey(entry, host, user string) (path string, inApp bool) {
	if strings.HasPrefix(entry, "vault://") {
		return "", true
	}
	entry = strings.Replace(entry, "%h", host, 1)
	entry = strings.Replace(entry, "%r", user, 1)
	return strings.TrimPrefix(entry, "file://"), false
}

// tabbyGroupPath names g and the groups above it, outermost first.
func tabbyGroupPath(g tabbyGroup, groups map[string]tabbyGroup) string {
	names := []string{g.Name}
	seen := map[string]bool{g.ID: true}
	for len(names) < maxGroupDepth && g.ParentID != "" && !seen[g.ParentID] {
		parent, ok := groups[g.ParentID]
		if !ok {
			break
		}
		seen[parent.ID] = true
		names = append(names, parent.Name)
		g = parent
	}
	slices.Reverse(names)
	return FolderPath(names)
}

// pick is the highest layer that sets the key, even to null; a node of Kind 0
// when none does, which reads as null.
func pick(layers []*tabbyOptions, field func(*tabbyOptions) *yaml.Node) *yaml.Node {
	for i := len(layers) - 1; i >= 0; i-- {
		if n := field(layers[i]); n.Kind != 0 {
			return n
		}
	}
	return &yaml.Node{}
}

func nodeString(n *yaml.Node) string {
	var s string
	if n.Kind != 0 && n.Kind != yaml.SequenceNode && n.Kind != yaml.MappingNode {
		_ = n.Decode(&s)
	}
	return s
}

func nodeInt(n *yaml.Node) (int, bool) {
	var v int
	if n.Kind == 0 || n.Decode(&v) != nil {
		return 0, false
	}
	return v, true
}

func nodeBool(n yaml.Node) bool {
	var v bool
	return n.Kind != 0 && n.Decode(&v) == nil && v
}

func hasKey(n yaml.Node, key string) bool {
	if n.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return true
		}
	}
	return false
}
