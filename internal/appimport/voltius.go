package appimport

import (
	"bytes"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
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
// decoded.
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
// once; neither it nor the decrypted text is kept, and the secrets in the
// text are never decoded.
func LoadVoltius(path, passphrase string) (Sessions, error) {
	f, err := os.Open(path) //nolint:gosec // a file the user chose to import
	if err != nil {
		return Sessions{}, apperr.Wrap(apperr.NotFound, "cannot open the Voltius export", err)
	}
	defer f.Close() //nolint:errcheck // read-only
	st, err := f.Stat()
	if err != nil {
		return Sessions{}, apperr.Wrap(apperr.NotFound, "cannot open the Voltius export", err)
	}
	if st.IsDir() {
		return Sessions{}, apperr.New(apperr.InvalidInput, "choose the Voltius export file, not its folder")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxVoltiusFile+1))
	if err != nil {
		return Sessions{}, apperr.Wrap(apperr.Internal, "cannot read the Voltius export", err)
	}
	defer clear(data)
	if len(data) > maxVoltiusFile {
		return Sessions{}, apperr.New(apperr.InvalidInput, "the Voltius export is larger than 16 MB")
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return Sessions{}, errNotVoltius()
	}
	var kind string
	if raw, ok := top["type"]; ok {
		_ = json.Unmarshal(raw, &kind) // not a string: not an envelope
	}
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
	return voltiusSessions(path, b), nil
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

func voltiusSessions(path string, b voltiusBundle) Sessions {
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

	for i, c := range conns {
		if c.Type != "" && c.Type != "ssh" {
			out.Skipped = append(out.Skipped, Skipped{Name: c.Name, Reason: SkipProtocol})
			continue
		}
		if c.Host == "" {
			out.Skipped = append(out.Skipped, Skipped{Name: c.Name, Reason: SkipNoHost})
			continue
		}
		s := Session{ID: voltiusID(c, i), Name: c.Name, Address: c.Host, Port: portOr22(c.Port),
			User: userOf(c.IdentityID, c.Username), Group: voltiusGroup(c.FolderID, folders)}
		switch c.AuthType {
		case "password":
			s.Password = true
			s.Notes = append(s.Notes, NotePassword)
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
			hop := Session{ID: "hop/" + s.ID + "/" + strconv.Itoa(j), Name: h.Host, Address: h.Host,
				User: userOf(h.IdentityID, h.Username), Port: portOr22(h.Port)}
			out.Hops = append(out.Hops, hop)
			s.Jump = append(s.Jump, hop.ID)
		}
		out.Sessions = append(out.Sessions, s)
	}
	return out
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
