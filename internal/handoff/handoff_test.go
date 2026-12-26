package handoff

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/apperr"
	"davish/internal/store"
)

type memKeyring map[string]string

func (m memKeyring) Set(s, u, v string) error { m[s+"|"+u] = v; return nil }
func (m memKeyring) Get(s, u string) (string, error) {
	if v, ok := m[s+"|"+u]; ok {
		return v, nil
	}
	return "", store.ErrNoSecret
}
func (m memKeyring) Delete(s, u string) error { delete(m, s+"|"+u); return nil }

func codeOf(err error) apperr.Code {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func desktop() []store.Server {
	return []store.Server{
		{ID: "b", Name: "bastion", Host: "bastion.example.com", Port: 22, User: "ops", Auth: store.AuthKey, KeyPath: "/Users/me/.ssh/id_ed25519"},
		{ID: "w", Name: "web-1", Host: "10.0.0.5", Port: 2222, User: "deploy", Auth: store.AuthPassword, JumpID: "b",
			Tag: "prod", Group: "Web", Color: "#e5484d", Notes: "root pw is in the vault",
			ProxyCommand: "nc %h %p", ControlPath: "/tmp/cm", MAC: "52:54:00:12:34:56", Distro: "ubuntu"},
		{ID: "r", Name: "win", Host: "win.example.com", User: "admin", Protocol: store.ProtocolRDP},
	}
}

// What goes in a code: the servers and their jump, nothing that is a secret
// or only means something on the computer.
func TestEncodeLeavesOutWhatStaysOnTheComputer(t *testing.T) {
	all := desktop()
	data, err := Encode([]store.Server{all[1], all[2]}, all)
	if err != nil {
		t.Fatal(err)
	}
	servers, jumps, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 2 || servers[0].Name != "bastion" || servers[1].Name != "web-1" {
		t.Fatalf("servers = %+v", servers)
	}
	if jumps[0] != -1 || jumps[1] != 0 {
		t.Errorf("jumps = %v", jumps)
	}
	web := servers[1]
	if web.Port != 2222 || web.Auth != store.AuthPassword || web.Tag != "prod" || web.Group != "Web" {
		t.Errorf("web-1 = %+v", web)
	}
	if servers[0].Auth != store.AuthAgent || servers[0].KeyPath != "" {
		t.Errorf("a key login becomes the app's own keys: %+v", servers[0])
	}
	for _, s := range servers {
		if s.Notes != "" || s.ProxyCommand != "" || s.ControlPath != "" || s.MAC != "" || s.Distro != "" || s.KeyPath != "" {
			t.Errorf("leaked: %+v", s)
		}
	}
	raw := fmt.Sprintf("%+v", servers)
	for _, word := range []string{"vault", "nc %h", "/tmp/cm", "id_ed25519", "52:54"} {
		if strings.Contains(raw, word) {
			t.Errorf("%q came through", word)
		}
	}
}

func TestEncodeRefusesTooMany(t *testing.T) {
	var many []store.Server
	for i := range 400 {
		many = append(many, store.Server{ID: fmt.Sprint(i), Name: fmt.Sprintf("srv-%d-%x", i, i*7919), Host: fmt.Sprintf("h%d-%x.example.net", i, i*104729), User: "u"})
	}
	if _, err := Encode(many, many); codeOf(err) != apperr.HandoffTooLarge {
		t.Errorf("err = %v", err)
	}
}

func TestDecodeRefusesOtherCodes(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("https://example.com"), {0x78, 0x9c, 1, 2, 3}} {
		if _, _, err := Decode(data); codeOf(err) != apperr.HandoffBad {
			t.Errorf("Decode(%q) err = %v", data, err)
		}
	}
}

func TestImportSkipsSavedServersAndKeepsJumps(t *testing.T) {
	ctx := context.Background()
	st := store.New(filepath.Join(t.TempDir(), "davish"), store.NewSecrets(memKeyring{}))
	have, err := st.Save(ctx, store.Server{Name: "already", Host: "bastion.example.com", Port: 22, User: "ops", Auth: store.AuthAgent})
	if err != nil {
		t.Fatal(err)
	}
	all := desktop()
	data, _ := Encode([]store.Server{all[1]}, all)
	servers, jumps, _ := Decode(data)
	added, err := Import(ctx, st, servers, jumps)
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || added[0].Name != "web-1" || added[0].JumpID != have.ID {
		t.Fatalf("added = %+v", added)
	}
	// Again: nothing new.
	again, err := Import(ctx, st, servers, jumps)
	if err != nil || len(again) != 0 {
		t.Errorf("second import added %+v, %v", again, err)
	}
}
