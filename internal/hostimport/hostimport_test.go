package hostimport

import (
	"context"
	"slices"
	"testing"

	"davish/internal/store"
)

// memSaver is an in-memory sshconfig.Saver.
type memSaver struct{ list []store.Server }

func (m *memSaver) Servers(context.Context) ([]store.Server, error) { return m.list, nil }

func (m *memSaver) Save(_ context.Context, s store.Server) (store.Server, error) {
	s.ID = "id-" + s.Name
	m.list = append(m.list, s)
	return s, nil
}

func TestImportKeepsNameGroupAndPasswordLogin(t *testing.T) {
	found := Sessions{Sessions: []Session{
		{ID: "h1", Name: "web", Group: "Clients", Address: "web.davitek.com", User: "deploy", Port: 22, Password: true},
		{ID: "h2", Name: "web", Address: "web2.davitek.com", Port: 2222},
	}}
	saver := &memSaver{list: []store.Server{{ID: "x", Name: "old", Host: "web2.davitek.com", Port: 2222, User: "me"}}}
	listing := List(found, saver.list, "me")
	if listing.Sessions[0].Exists || !listing.Sessions[1].Exists {
		t.Fatalf("exists = %+v", listing.Sessions)
	}
	added, err := Import(context.Background(), saver, found, []string{"h1", "h2"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 {
		t.Fatalf("added = %+v (the second is already saved)", added)
	}
	a := added[0]
	if a.Name != "web" || a.Group != "Clients" || a.Auth != store.AuthPassword || a.User != "deploy" {
		t.Errorf("saved = %+v", a)
	}
	if _, err := Import(context.Background(), saver, found, []string{"nope"}, "me"); err == nil {
		t.Error("an unknown id was accepted")
	}
	if !slices.ContainsFunc(saver.list, func(s store.Server) bool { return s.Name == "old" }) {
		t.Error("a saved server was lost")
	}
}
