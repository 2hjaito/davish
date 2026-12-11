package appimport

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strconv"

	"golang.org/x/crypto/chacha20poly1305"

	"davish/internal/apperr"
)

// maxVoltiusFile bounds the export read.
const maxVoltiusFile = 16 << 20

// Voltius's encrypted envelope: PBKDF2-SHA256 and XChaCha20-Poly1305.
const (
	voltiusRounds  = 100000
	voltiusKeyLen  = 32
	voltiusSaltLen = 16
)

// The structs below declare only what is read: a password, key, passphrase,
// note, command or environment variable has no field, so it is never
// decoded. Passwords have their own structs (voltiusSecrets), decoded only
// when the user asks for them.
type voltiusFolder struct {
	EID        string `json:"_eid"`
	Name       string `json:"name"`
	ObjectType string `json:"object_type"`
	Parent     string `json:"parent_folder_eid"`
}

type voltiusHop struct {
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Username     string `json:"username"`
	ConnectionID string `json:"_connection_eid"`
	IdentityID   string `json:"_identity_eid"`
}

type voltiusConn struct {
	EID        string       `json:"_eid"`
	Name       string       `json:"name"`
	Host       string       `json:"host"`
	Port       int          `json:"port"`
	Username   string       `json:"username"`
	AuthType   string       `json:"auth_type"`
	Type       string       `json:"connection_type"`
	FolderID   string       `json:"_folder_eid"`
	IdentityID string       `json:"_identity_eid"`
	JumpHosts  []voltiusHop `json:"jump_hosts"`
	Proxy      *struct {
		Mode string `json:"mode"`
	} `json:"proxy"`
	PortKnock *struct {
		Enabled bool `json:"enabled"`
	} `json:"port_knock"`
	Netbird json.RawMessage `json:"netbird"`
}

type voltiusIdentity struct {
	EID      string `json:"_eid"`
	Username string `json:"username"`
}

type voltiusBundle struct {
	Version      json.Number       `json:"version"`
	Connections  *[]voltiusConn    `json:"connections"`
	Folders      []voltiusFolder   `json:"folders"`
	Identities   []voltiusIdentity `json:"identities"`
	IdentityRefs []voltiusIdentity `json:"identityRefs"`
	Forwards     []struct {
		ConnectionIDs []string `json:"_connection_eids"`
	} `json:"portForwardingRules"`
}

// voltiusSecret is the password of a connection or an identity. Nothing
// else secret is declared: keys, passphrases, TOTP and the rest stay
// undecoded even then.
type voltiusSecret struct {
	EID      string `json:"_eid"`
	Password string `json:"password"`
}

// voltiusSecrets is decoded only when passwords are asked for (#459).
// Connections line up with voltiusBundle.Connections by position, since
// _eid may be missing.
type voltiusSecrets struct {
	Connections []voltiusSecret `json:"connections"`
	Identities  []voltiusSecret `json:"identities"`
}

type voltiusEnvelope struct {
	Type    string      `json:"type"`
	Version json.Number `json:"version"`
	Cipher  string      `json:"cipher"`
	Salt    string      `json:"salt"`
	Nonce   string      `json:"nonce"`
	Data    string      `json:"data"`
}

// LoadVoltius reads the SSH connections of a Voltius export at path, plain
// or encrypted. The passphrase is only used to open an encrypted export,
// once; neither it nor the decrypted text is kept. The secrets in the text
// are never decoded, except, when withPasswords is set, the password of
// each connection that logs in with one (#459).
func LoadVoltius(path, passphrase string, withPasswords bool) (Sessions, error) {
	data, err := readImportFile(path, "Voltius export", maxVoltiusFile)
	if err != nil {
		return Sessions{}, err
	}
	defer clear(data)
	// Only the type is decoded here: the rest of a plain export holds the
	// secrets, which must not be copied out of data.
	var probe struct {
		Type json.RawMessage `json:"type"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return Sessions{}, errNotVoltius()
	}
	var kind string
	_ = json.Unmarshal(probe.Type, &kind) // absent or not a string: not an envelope
	if kind == "voltius-encrypted" {
		plain, err := openVoltius(data, passphrase)
		if err != nil {
			return Sessions{}, err
		}
		defer clear(plain)
		data = plain
	}
	var b voltiusBundle
	if err := json.Unmarshal(data, &b); err != nil || b.Version != "1" || b.Connections == nil {
		return Sessions{}, errNotVoltius()
	}
	var secrets *voltiusSecrets
	if withPasswords {
		secrets = &voltiusSecrets{}
		if err := json.Unmarshal(data, secrets); err != nil {
			return Sessions{}, errNotVoltius()
		}
	}
	found := voltiusSessions(path, b, secrets)
	found.Passwords = withPasswords
	return found, nil
}

func errNotVoltius() error {
	return apperr.New(apperr.ImportFormatUnknown, "this is not a Voltius export")
}

// openVoltius decrypts an encrypted export; the caller clears the result.
func openVoltius(data []byte, passphrase string) ([]byte, error) {
	var env voltiusEnvelope
	if err := json.Unmarshal(data, &env); err != nil || env.Version != "2" || env.Cipher != "xchacha20poly1305" {
		return nil, errNotVoltius()
	}
	if passphrase == "" {
		return nil, apperr.New(apperr.ImportPassphraseNeeded, "the Voltius export is encrypted: enter its passphrase")
	}
	wrong := apperr.New(apperr.ImportPassphraseWrong, "wrong passphrase, or the file is damaged")
	salt, err1 := base64.StdEncoding.DecodeString(env.Salt)
	nonce, err2 := base64.StdEncoding.DecodeString(env.Nonce)
	sealed, err3 := base64.StdEncoding.DecodeString(env.Data)
	if err1 != nil || err2 != nil || err3 != nil || len(salt) != voltiusSaltLen || len(nonce) != chacha20poly1305.NonceSizeX {
		return nil, wrong
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, voltiusRounds, voltiusKeyLen)
	if err != nil {
		return nil, wrong
	}
	defer clear(key)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, wrong
	}
	plain, err := aead.Open(nil, nonce, sealed, nil)
	if err != nil {
		return nil, wrong
	}
	return plain, nil
}

// voltiusSessions turns the bundle into sessions; secrets is nil unless
// passwords were asked for.
func voltiusSessions(path string, b voltiusBundle, secrets *voltiusSecrets) Sessions {
	out := Sessions{Path: path, Sessions: []Session{}, Skipped: []Skipped{}}
	conns := *b.Connections

	folders := make(map[string]voltiusFolder, len(b.Folders))
	for _, f := range b.Folders {
		if _, dup := folders[f.EID]; !dup && (f.ObjectType == "" || f.ObjectType == "connection") {
			folders[f.EID] = f
		}
	}
	users := make(map[string]string, len(b.Identities)+len(b.IdentityRefs))
	for _, list := range [][]voltiusIdentity{b.Identities, b.IdentityRefs} {
		for _, id := range list {
			if _, dup := users[id.EID]; !dup {
				users[id.EID] = id.Username
			}
		}
	}
	inFile := make(map[string]bool, len(conns))
	for i, c := range conns {
		inFile[voltiusID(c, i)] = true
	}
	forwarded := map[string]bool{}
	for _, r := range b.Forwards {
		for _, id := range r.ConnectionIDs {
			forwarded[id] = true
		}
	}
	userOf := func(identity, username string) string {
		if u := users[identity]; u != "" {
			return u
		}
		return username
	}
	passwordOf := voltiusPasswords(b, secrets)

	// hopBase is each session's id made unique the way prepare numbers
	// repeated ids, so a repeated _eid keeps its own hop ids.
	taken := map[string]bool{}
	for i, c := range conns {
		if c.Type != "" && c.Type != "ssh" {
			out.Skipped = append(out.Skipped, Skipped{Name: c.Name, Reason: SkipProtocol})
			continue
		}
		if c.Host == "" {
			out.Skipped = append(out.Skipped, Skipped{Name: c.Name, Reason: SkipNoHost})
			continue
		}
		hopBase := uniqueID(voltiusID(c, i), taken)
		s := Session{ID: voltiusID(c, i), Name: c.Name, Address: c.Host, Port: portOr22(c.Port),
			User: userOf(c.IdentityID, c.Username), Group: voltiusGroup(c.FolderID, folders)}
		switch c.AuthType {
		case "password":
			s.Password = true
			if s.password = passwordOf(i, c.IdentityID); s.password != nil {
				s.PasswordImported = true
			} else {
				s.Notes = append(s.Notes, NotePassword)
			}
		case "key":
			s.Notes = append(s.Notes, NoteKeyInApp)
		}
		if c.Proxy != nil && slices.Contains([]string{"socks5", "http", "https"}, c.Proxy.Mode) {
			s.Notes = append(s.Notes, NoteProxy)
		}
		if c.PortKnock != nil && c.PortKnock.Enabled {
			s.Notes = append(s.Notes, NoteKnock)
		}
		if n := bytes.TrimSpace(c.Netbird); len(n) > 0 && string(n) != "null" {
			s.Notes = append(s.Notes, NoteNetbird)
		}
		if forwarded[c.EID] {
			s.Notes = append(s.Notes, NoteTunnel)
		}
		for j, h := range c.JumpHosts {
			if inFile[h.ConnectionID] && h.ConnectionID != "" {
				s.Jump = append(s.Jump, h.ConnectionID)
				continue
			}
			hop := Session{ID: "hop/" + hopBase + "/" + strconv.Itoa(j), Name: h.Host, Address: h.Host,
				User: userOf(h.IdentityID, h.Username), Port: portOr22(h.Port)}
			out.Hops = append(out.Hops, hop)
			s.Jump = append(s.Jump, hop.ID)
		}
		out.Sessions = append(out.Sessions, s)
	}
	return out
}

// voltiusPasswords returns the password of the connection at index i, the
// way Voltius picks it when it connects: an identity in the export wins
// (even with no password), one left out of it (identityRefs) has none to
// give, and otherwise it is the connection's own. nil means none, and is
// all it returns when secrets is nil.
func voltiusPasswords(b voltiusBundle, secrets *voltiusSecrets) func(i int, identity string) password {
	if secrets == nil {
		return func(int, string) password { return nil }
	}
	// First entry wins, as for users; an _eid in both lists is the identity's.
	identities := make(map[string]string, len(secrets.Identities))
	for _, id := range secrets.Identities {
		if _, dup := identities[id.EID]; !dup {
			identities[id.EID] = id.Password
		}
	}
	refs := make(map[string]bool, len(b.IdentityRefs))
	for _, id := range b.IdentityRefs {
		refs[id.EID] = true
	}
	return func(i int, identity string) password {
		if identity != "" {
			if pw, ok := identities[identity]; ok {
				return newPassword(pw)
			}
			if refs[identity] {
				return nil
			}
		}
		if i < len(secrets.Connections) {
			return newPassword(secrets.Connections[i].Password)
		}
		return nil
	}
}

func voltiusID(c voltiusConn, index int) string {
	if c.EID != "" {
		return c.EID
	}
	return "voltius-" + strconv.Itoa(index)
}

func portOr22(p int) int {
	if p == 0 {
		return 22
	}
	return p
}

// voltiusGroup is the folder path of a connection, outermost first; it stops
// at a folder it has seen or after maxGroupDepth levels.
func voltiusGroup(id string, folders map[string]voltiusFolder) string {
	var names []string
	seen := map[string]bool{}
	for id != "" && len(names) < maxGroupDepth && !seen[id] {
		f, ok := folders[id]
		if !ok {
			break
		}
		seen[id] = true
		names = append(names, f.Name)
		id = f.Parent
	}
	slices.Reverse(names)
	return FolderPath(names)
}
