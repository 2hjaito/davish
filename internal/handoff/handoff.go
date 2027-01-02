// Package handoff moves the list of servers from the desktop to the phone
// app through a QR code (ADR 0050). It carries no secret: passwords,
// passphrases and keys never live in a server's settings, and what only
// means something on the computer (the key file's path, a ProxyCommand, a
// ControlMaster socket) or may hold private words (notes) is left out. A
// server that logged in with a key logs in on the phone with the keys in
// the app's own ~/.ssh, imported or made there.
package handoff

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"davish/internal/apperr"
	"davish/internal/store"
)

// MaxBytes is what one QR code holds in byte mode at the lowest error
// correction (version 40-L), less room for the error correction we use.
const MaxBytes = 2300

// MaxServers bounds a code read on the phone, whatever it claims.
const MaxServers = 300

type entry struct {
	Name     string `json:"n"`
	Host     string `json:"h"`
	Port     int    `json:"p,omitempty"`
	User     string `json:"u"`
	Password bool   `json:"pw,omitempty"`
	Color    string `json:"c,omitempty"`
	Tag      string `json:"t,omitempty"`
	Group    string `json:"g,omitempty"`
	Protocol string `json:"pr,omitempty"`
	Domain   string `json:"d,omitempty"`
	// Jump is 1 + the index of the jump server in the same code, 0 for none.
	Jump int `json:"j,omitempty"`
}

type payload struct {
	V       int     `json:"v"`
	Servers []entry `json:"s"`
}

// Encode packs servers (in order) for a QR code: zlib-compressed JSON. A
// jump server is included when a server needs it. It fails with
// HANDOFF_TOO_LARGE when they do not fit in one code.
func Encode(servers []store.Server, all []store.Server) ([]byte, error) {
	byID := map[string]store.Server{}
	for _, s := range all {
		byID[s.ID] = s
	}
	var list []store.Server
	index := map[string]int{}
	var add func(s store.Server)
	add = func(s store.Server) {
		if _, ok := index[s.ID]; ok {
			return
		}
		if j, ok := byID[s.JumpID]; ok && s.JumpID != "" {
			add(j) // the jump first, so a server points back to it
		}
		index[s.ID] = len(list)
		list = append(list, s)
	}
	for _, s := range servers {
		if s.RDP() {
			continue // Remote Desktop opens a client the phone does not have
		}
		if s.WSL() {
			continue // a WSL distribution is this computer's, not the phone's
		}
		add(s)
	}
	p := payload{V: 1}
	for _, s := range list {
		e := entry{
			Name: s.Name, Host: s.Host, Port: s.Port, User: s.User,
			Password: s.Auth == store.AuthPassword,
			Color:    s.Color, Tag: s.Tag, Group: s.Group, Protocol: string(s.Protocol), Domain: s.Domain,
		}
		if e.Port == 22 {
			e.Port = 0
		}
		if i, ok := index[s.JumpID]; ok && s.JumpID != "" {
			e.Jump = i + 1
		}
		p.Servers = append(p.Servers, e)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w, _ := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > MaxBytes {
		return nil, apperr.New(apperr.HandoffTooLarge, fmt.Sprintf("%d servers do not fit in one code", len(list)))
	}
	return buf.Bytes(), nil
}

// Decode reads a code made by Encode, and refuses anything else.
func Decode(data []byte) ([]store.Server, []int, error) {
	bad := apperr.New(apperr.HandoffBad, "not a Davish server list")
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, nil, bad
	}
	raw, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return nil, nil, bad
	}
	var p payload
	if err := json.Unmarshal(raw, &p); err != nil || p.V != 1 || len(p.Servers) == 0 || len(p.Servers) > MaxServers {
		return nil, nil, bad
	}
	servers := make([]store.Server, len(p.Servers))
	jumps := make([]int, len(p.Servers))
	for i, e := range p.Servers {
		if e.Jump < 0 || e.Jump > i {
			return nil, nil, bad // a jump comes before the server using it
		}
		auth := store.AuthAgent
		if e.Password {
			auth = store.AuthPassword
		}
		proto := store.Protocol(e.Protocol)
		if proto == store.ProtocolRDP {
			return nil, nil, bad
		}
		port := e.Port
		if port == 0 {
			port = 22
		}
		servers[i] = store.Server{
			Name: strings.TrimSpace(e.Name), Host: strings.TrimSpace(e.Host), Port: port, User: strings.TrimSpace(e.User),
			Auth: auth, Color: e.Color, Tag: e.Tag, Group: e.Group, Protocol: proto, Domain: e.Domain,
		}
		jumps[i] = e.Jump - 1
	}
	return servers, jumps, nil
}

// Saver is the part of store.Store Import needs.
type Saver interface {
	Servers(ctx context.Context) ([]store.Server, error)
	Save(ctx context.Context, srv store.Server) (store.Server, error)
}

// Import saves the servers read from a code, skipping one already saved
// with the same user, host and port (its jump still resolves to it), and
// returns those added. store.Save checks every field.
func Import(ctx context.Context, st Saver, servers []store.Server, jumps []int) ([]store.Server, error) {
	existing, err := st.Servers(ctx)
	if err != nil {
		return nil, err
	}
	key := func(s store.Server) string { return fmt.Sprintf("%s@%s:%d", s.User, strings.ToLower(s.Host), s.Port) }
	have := map[string]string{}
	for _, s := range existing {
		have[key(s)] = s.ID
	}
	ids := make([]string, len(servers))
	var added []store.Server
	for i, s := range servers {
		if id, ok := have[key(s)]; ok {
			ids[i] = id
			continue
		}
		if jumps[i] >= 0 {
			s.JumpID = ids[jumps[i]]
		}
		saved, err := st.Save(ctx, s)
		if err != nil {
			return added, err
		}
		ids[i] = saved.ID
		have[key(s)] = saved.ID
		added = append(added, saved)
	}
	return added, nil
}
