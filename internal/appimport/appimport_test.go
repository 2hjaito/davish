package appimport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"davish/internal/apperr"
	"davish/internal/store"
)

// memSaver keeps servers in memory and refuses what the store would refuse.
type memSaver struct {
	list []store.Server
	n    int
}

func (m *memSaver) Servers(context.Context) ([]store.Server, error) { return m.list, nil }

func (m *memSaver) Save(_ context.Context, s store.Server) (store.Server, error) {
	if err := store.Check(s); err != nil {
		return store.Server{}, err
	}
	m.n++
	s.ID = fmt.Sprintf("srv-%d", m.n)
	m.list = append(m.list, s)
	return s, nil
}

func byID(t *testing.T, l Listing, id string) Candidate {
	t.Helper()
	for _, c := range l.Sessions {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("session %q not listed: %+v", id, l.Sessions)
	return Candidate{}
}

func TestListUserAndExists(t *testing.T) {
	found := Sessions{Sessions: []Session{{ID: "a", Name: "web", Address: "web1", Port: 22}}}
	saved := []store.Server{{ID: "x", Name: "web", User: "me", Host: "web1", Port: 22}}
	l := List(found, saved, "me")
	c := byID(t, l, "a")
	if c.User != "me" || !c.Exists {
		t.Errorf("got %+v", c)
	}
}

func TestListEmptyIsNotNil(t *testing.T) {
	l := List(Sessions{Path: "/p"}, nil, "me")
	if l.Path != "/p" || l.Sessions == nil || l.Skipped == nil {
		t.Errorf("got %#v", l)
	}
}

func TestPrepareNormalizesHost(t *testing.T) {
	found := Sessions{Sessions: []Session{
		{ID: "a", Name: "a", Address: " web1 ", User: "u", Port: 22},
		{ID: "b", Name: "b", Address: "[2001:db8::1]", User: "u", Port: 22},
	}}
	l := List(found, nil, "me")
	if len(l.Skipped) != 0 {
		t.Fatalf("skipped %+v", l.Skipped)
	}
	if a := byID(t, l, "a"); a.Address != "web1" {
		t.Errorf("a = %q", a.Address)
	}
	if b := byID(t, l, "b"); b.Address != "2001:db8::1" {
		t.Errorf("b = %q", b.Address)
	}
}

func TestPrepareTrimsLikeTheStore(t *testing.T) {
	// The store trims user and key path before it checks them: so does
	// the listing, so neither is refused nor fails the import halfway.
	found := Sessions{Sessions: []Session{{ID: "a", Name: "a", Address: "web1", User: " deploy ", Port: 22, KeyFile: " "}}}
	c := byID(t, List(found, nil, "me"), "a")
	if c.User != "deploy" || c.KeyFile != "" {
		t.Errorf("got %+v", c)
	}
	added, err := Import(context.Background(), &memSaver{}, nil, found, []string{"a"}, "me")
	if err != nil || len(added) != 1 || added[0].User != "deploy" || added[0].Auth != store.AuthAgent {
		t.Errorf("added %+v, err %v", added, err)
	}
}

func TestListSkipsBadHostAndUser(t *testing.T) {
	found := Sessions{
		Sessions: []Session{
			{ID: "a", Name: "legacy", Address: "web_01.internal", User: "u", Port: 22},
			{ID: "b", Name: "john", Address: "web1", User: "John Doe", Port: 22},
			{ID: "c", Name: "ok", Address: "web2", User: "u", Port: 22},
		},
		Skipped: []Skipped{{Name: "console", Reason: SkipProtocol}},
	}
	l := List(found, nil, "me")
	want := []Skipped{
		{Name: "console", Reason: SkipProtocol},
		{Name: "legacy", Reason: SkipBadHost, Detail: "web_01.internal"},
		{Name: "john", Reason: SkipBadUser, Detail: "John Doe"},
	}
	if !slices.Equal(l.Skipped, want) {
		t.Errorf("skipped = %+v", l.Skipped)
	}
	if len(l.Sessions) != 1 || l.Sessions[0].ID != "c" {
		t.Errorf("sessions = %+v", l.Sessions)
	}
}

func TestJumps(t *testing.T) {
	ses := func(id string, jump ...string) Session {
		host := strings.ReplaceAll(strings.ToLower(id), "/", "-") + ".example.com"
		return Session{ID: id, Name: id, Address: host, User: "u", Port: 22, Jump: jump}
	}
	// chain returns s0 → s1 → … → sN, each jumping through the next.
	chain := func(n int) []Session {
		var out []Session
		for i := range n {
			out = append(out, ses(fmt.Sprintf("s%d", i), fmt.Sprintf("s%d", i+1)))
		}
		return append(out, ses(fmt.Sprintf("s%d", n)))
	}
	tests := []struct {
		name    string
		found   Sessions
		id      string
		via     string
		missing bool // dropped with the note jumpMissing
		dropped bool // dropped without a note
	}{
		{name: "through another", found: Sessions{Sessions: []Session{ses("A", "B"), ses("B")}}, id: "A", via: "B"},
		{name: "through several", found: Sessions{Sessions: []Session{ses("A", "B", "C"), ses("B"), ses("C")}}, id: "A", via: "B, C"},
		{name: "unknown hop", found: Sessions{Sessions: []Session{ses("A", "nope")}}, id: "A", missing: true},
		{name: "loop A", found: Sessions{Sessions: []Session{ses("A", "B"), ses("B", "A")}}, id: "A", missing: true},
		{name: "loop B", found: Sessions{Sessions: []Session{ses("A", "B"), ses("B", "A")}}, id: "B", missing: true},
		{name: "through itself", found: Sessions{Sessions: []Session{ses("A", "A")}}, id: "A", missing: true},
		{name: "itself as a later hop", found: Sessions{Sessions: []Session{ses("A", "B"), ses("B", "C", "A"), ses("C")}}, id: "A", missing: true},
		{
			name:  "hop refused by the store",
			found: Sessions{Sessions: []Session{ses("A", "B"), {ID: "B", Name: "B", Address: "b_1.internal", Port: 22}}},
			id:    "A", missing: true,
		},
		{
			name:  "inline hop",
			found: Sessions{Sessions: []Session{ses("A", "hop/A/0")}, Hops: []Session{ses("hop/A/0")}},
			id:    "A", via: "hop/A/0",
		},
		{
			name:  "inline hop refused by the store",
			found: Sessions{Sessions: []Session{ses("A", "hop/A/0")}, Hops: []Session{{ID: "hop/A/0", Address: "a b", Port: 22}}},
			id:    "A", missing: true,
		},
		{
			// B's own jump is dropped, so B is reached directly: A keeps B.
			name:  "hop whose own jump is missing",
			found: Sessions{Sessions: []Session{ses("A", "B"), ses("B", "nope")}},
			id:    "A", via: "B",
		},
		{name: "eight hops", found: Sessions{Sessions: chain(8)}, id: "s0", via: "s1"},
		{name: "nine hops", found: Sessions{Sessions: chain(9)}, id: "s0", missing: true},
		{
			name: "proxy command wins",
			found: Sessions{Sessions: []Session{
				{ID: "A", Name: "A", Address: "a.example.com", User: "u", Port: 22, Jump: []string{"B"}, ProxyCommand: "nc %h %p"},
				ses("B"),
			}},
			id: "A", dropped: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := byID(t, List(tc.found, nil, "me"), tc.id)
			if got := slices.Contains(c.Notes, NoteJumpMissing); got != tc.missing {
				t.Errorf("jumpMissing = %v, notes %v", got, c.Notes)
			}
			if c.Via != tc.via {
				t.Errorf("via = %q, want %q", c.Via, tc.via)
			}
			if gone := c.Jump == nil; gone != (tc.missing || tc.dropped) {
				t.Errorf("jump = %v", c.Jump)
			}
			if tc.dropped && len(c.Notes) != 0 {
				t.Errorf("notes = %v", c.Notes)
			}
		})
	}
}

func TestJumpMissingOnce(t *testing.T) {
	found := Sessions{Sessions: []Session{
		{ID: "A", Name: "A", Address: "a.example.com", User: "u", Port: 22, Jump: []string{"x", "y"}, Notes: []string{NoteJumpMissing}},
	}}
	c := byID(t, List(found, nil, "me"), "A")
	if !slices.Equal(c.Notes, []string{NoteJumpMissing}) {
		t.Errorf("notes = %v", c.Notes)
	}
}

func TestPrepareLeavesFoundAlone(t *testing.T) {
	// The notes have room to grow: adding jumpMissing must not use it.
	backing := []string{NotePassword, "", "", ""}
	found := Sessions{Sessions: []Session{{ID: "A", Name: "A\nB", Address: " a.example.com ", Port: 22, Jump: []string{"nope"}, Notes: backing[:1]}}}
	List(found, nil, "me")
	s := found.Sessions[0]
	if s.Name != "A\nB" || s.Address != " a.example.com " || s.User != "" || len(s.Jump) != 1 || backing[1] != "" {
		t.Errorf("found changed: %+v, notes %q", s, backing)
	}
}

func TestImportChainAndHop(t *testing.T) {
	found := Sessions{
		Sessions: []Session{
			{ID: "c0", Name: "bastion", Address: "bastion.example.com", User: "admin", Port: 22},
			{ID: "c2", Name: "web", Group: "Prod / EU", Address: "10.0.1.5", User: "root", Port: 2222,
				Password: true, Jump: []string{"hop/c2/0", "c0"}},
		},
		Hops: []Session{{ID: "hop/c2/0", Name: "edge.example.com", Address: "edge.example.com", User: "edge-ops", Port: 22}},
	}
	s := &memSaver{}
	added, err := Import(context.Background(), s, nil, found, []string{"c2"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 3 {
		t.Fatalf("added %+v", added)
	}
	edge, bastion, web := added[0], added[1], added[2]
	if edge.Name != "edge.example.com" || edge.Host != "edge.example.com" || edge.User != "edge-ops" || edge.JumpID != "" {
		t.Errorf("edge = %+v", edge)
	}
	if bastion.Name != "bastion" || bastion.User != "admin" || bastion.JumpID != edge.ID {
		t.Errorf("bastion = %+v", bastion)
	}
	if web.Name != "web" || web.Port != 2222 || web.JumpID != bastion.ID || web.Auth != store.AuthPassword || web.Group != "Prod / EU" {
		t.Errorf("web = %+v", web)
	}
}

func TestImportDuplicateEndpoint(t *testing.T) {
	found := Sessions{Sessions: []Session{
		{ID: "a", Name: "web", Address: "web1", User: "deploy", Port: 22},
		{ID: "b", Name: "web (copy)", Address: "web1", User: "deploy", Port: 22},
	}}
	s := &memSaver{}
	added, err := Import(context.Background(), s, nil, found, []string{"a", "b"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || len(s.list) != 1 {
		t.Errorf("added %+v, saved %+v", added, s.list)
	}
}

func TestImportFitsNameAndGroup(t *testing.T) {
	long := strings.Repeat("é", 35) // 70 bytes
	group := FolderPath([]string{"A very long outer folder name here", "Inner"})
	found := Sessions{Sessions: []Session{
		{ID: "a", Name: "line1\nline2", Address: "a.example.com", User: "u", Port: 22},
		{ID: "b", Name: long, Address: "b.example.com", User: "u", Port: 22, Group: group},
		{ID: "c", Name: "", Address: "c.example.com", User: "u", Port: 22, Group: FolderPath([]string{"Ops\x1b", "\u009bEdge\x00"})},
	}}
	s := &memSaver{}
	added, err := Import(context.Background(), s, nil, found, []string{"a", "b", "c"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 3 {
		t.Fatalf("added %+v", added)
	}
	if added[0].Name != "line1 line2" {
		t.Errorf("name = %q", added[0].Name)
	}
	if n := added[1].Name; len(n) > 64 || !utf8.ValidString(n) || n == "" {
		t.Errorf("long name = %q (%d bytes)", n, len(n))
	}
	if added[1].Group != "Inner" {
		t.Errorf("group = %q", added[1].Group)
	}
	if added[2].Name != "c.example.com" || added[2].Group != "Ops / Edge" {
		t.Errorf("c = %+v", added[2])
	}
}

func TestFolderPath(t *testing.T) {
	if got := FolderPath([]string{" Prod ", "", "EU\tWest"}); got != "Prod / EU West" {
		t.Errorf("got %q", got)
	}
	if got := FolderPath(nil); got != "" {
		t.Errorf("empty = %q", got)
	}
}

func TestImportUnknownID(t *testing.T) {
	found := Sessions{Sessions: []Session{
		{ID: "a", Name: "ok", Address: "web1", User: "u", Port: 22},
		{ID: "bad", Name: "legacy", Address: "web_01.internal", User: "u", Port: 22},
	}}
	for _, id := range []string{"zzz", "bad"} {
		s := &memSaver{}
		_, err := Import(context.Background(), s, nil, found, []string{"a", id}, "me")
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != apperr.NotFound || !strings.Contains(ae.Message, id) {
			t.Errorf("%s: err = %v", id, err)
		}
		if len(s.list) != 0 {
			t.Errorf("%s: saved %+v", id, s.list)
		}
	}
}

func TestImportLongChain(t *testing.T) {
	// s0 → s1 → … → s9: s1's eight hops import as they are; s0 would need
	// nine, so it imports without its jump instead of failing the import.
	var found Sessions
	for i := range 10 {
		s := Session{ID: fmt.Sprintf("s%d", i), Name: fmt.Sprintf("s%d", i), Address: fmt.Sprintf("s%d.example.com", i), User: "u", Port: 22}
		if i < 9 {
			s.Jump = []string{fmt.Sprintf("s%d", i+1)}
		}
		found.Sessions = append(found.Sessions, s)
	}
	s := &memSaver{}
	added, err := Import(context.Background(), s, nil, found, []string{"s0", "s1"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 10 {
		t.Fatalf("added %d: %+v", len(added), added)
	}
	if added[0].Name != "s0" || added[0].JumpID != "" {
		t.Errorf("s0 = %+v", added[0])
	}
	if added[1].Name != "s9" || added[len(added)-1].Name != "s1" || added[len(added)-1].JumpID != added[len(added)-2].ID {
		t.Errorf("chain = %+v", added)
	}
}

func TestPrepareDuplicateIDs(t *testing.T) {
	found := Sessions{Sessions: []Session{
		{ID: "a", Name: "one", Address: "web1", User: "u", Port: 22},
		{ID: "a", Name: "two", Address: "web2", User: "u", Port: 22},
		{ID: "a", Name: "three", Address: "web3", User: "u", Port: 22},
	}}
	l := List(found, nil, "me")
	var ids []string
	for _, c := range l.Sessions {
		ids = append(ids, c.ID)
	}
	if want := []string{"a", "a#2", "a#3"}; !slices.Equal(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	s := &memSaver{}
	added, err := Import(context.Background(), s, nil, found, []string{"a#3"}, "me")
	if err != nil || len(added) != 1 || added[0].Host != "web3" {
		t.Fatalf("added %+v, err %v", added, err)
	}
}

func TestPrepareDuplicateHopID(t *testing.T) {
	found := Sessions{
		Sessions: []Session{
			{ID: "a", Name: "one", Address: "web1", User: "u", Port: 22},
			{ID: "b", Name: "two", Address: "web2", User: "u", Port: 22, Jump: []string{"a"}},
		},
		Hops: []Session{{ID: "a", Name: "hop", Address: "hop1", User: "u", Port: 22}},
	}
	p := prepare(found, "me")
	if len(p.Hops) != 1 || p.Hops[0].ID != "a#2" {
		t.Fatalf("hops %+v", p.Hops)
	}
	if p.Sessions[1].Via != "one" {
		t.Errorf("via = %q, want the first session", p.Sessions[1].Via)
	}
}

func TestPrepareBadPort(t *testing.T) {
	found := Sessions{Sessions: []Session{{ID: "a", Name: "web", Address: "web1", User: "u", Port: 70000}}}
	l := List(found, nil, "me")
	if len(l.Sessions) != 0 || len(l.Skipped) != 1 {
		t.Fatalf("got %+v", l)
	}
	if sk := l.Skipped[0]; sk.Name != "web" || sk.Reason != SkipBadHost || sk.Detail != "web1:70000" {
		t.Errorf("skipped %+v", sk)
	}
	found = Sessions{Sessions: []Session{{ID: "a", Name: "v6", Address: "2001:db8::1", User: "u", Port: 70000}}}
	l = List(found, nil, "me")
	if len(l.Skipped) != 1 || l.Skipped[0].Detail != "[2001:db8::1]:70000" {
		t.Errorf("skipped %+v", l.Skipped)
	}
}

func TestPrepareProxyNoteOnce(t *testing.T) {
	found := Sessions{Sessions: []Session{{ID: "a", Name: "web", Address: "web1", User: "u", Port: 22,
		Notes: []string{NoteProxy}, ProxyCommand: strings.Repeat("x", 3000)}}}
	c := byID(t, List(found, nil, "me"), "a")
	n := 0
	for _, x := range c.Notes {
		if x == NoteProxy {
			n++
		}
	}
	if c.ProxyCommand != "" || n != 1 {
		t.Errorf("proxy %q, notes %v", c.ProxyCommand, c.Notes)
	}
}

func TestImportReusesSavedJumpHost(t *testing.T) {
	found := Sessions{Sessions: []Session{
		{ID: "b", Name: "bastion", Address: "bastion.example.com", User: "admin", Port: 22},
		{ID: "w", Name: "web", Address: "web1", User: "root", Port: 22, Jump: []string{"b"}},
	}}
	s := &memSaver{list: []store.Server{{ID: "saved-b", Name: "my bastion", Host: "bastion.example.com", Port: 22, User: "admin"}}}
	added, err := Import(context.Background(), s, nil, found, []string{"w"}, "me")
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || len(s.list) != 2 {
		t.Fatalf("added %+v, saved %+v", added, s.list)
	}
	if added[0].Name != "web" || added[0].JumpID != "saved-b" {
		t.Errorf("web = %+v", added[0])
	}
}

func TestPrepareBadProxyCommand(t *testing.T) {
	found := Sessions{Sessions: []Session{{ID: "a", Name: "web", Address: "web1", User: "u", Port: 22,
		ProxyCommand: strings.Repeat("x", 3000)}}}
	l := List(found, nil, "me")
	if len(l.Sessions) != 1 {
		t.Fatalf("got %+v", l)
	}
	c := l.Sessions[0]
	if c.ProxyCommand != "" || !slices.Contains(c.Notes, NoteProxy) {
		t.Errorf("proxy %q, notes %v", c.ProxyCommand, c.Notes)
	}
}

func TestPrepareBadHopPort(t *testing.T) {
	found := Sessions{
		Sessions: []Session{{ID: "a", Name: "web", Address: "web1", User: "u", Port: 22, Jump: []string{"h"}}},
		Hops:     []Session{{ID: "h", Name: "hop", Address: "hop1", User: "u", Port: 70000}},
	}
	l := List(found, nil, "me")
	c := byID(t, l, "a")
	if !slices.Contains(c.Notes, NoteJumpMissing) || c.Via != "" {
		t.Errorf("got %+v", c)
	}
}

// A refused first copy still owns its id: a later entry with the same id is
// renamed, so a jump naming the id is visibly dropped, not sent elsewhere.
func TestPrepareRefusedFirstDuplicate(t *testing.T) {
	good := func(id, name, host string) Session {
		return Session{ID: id, Name: name, Address: host, User: "u", Port: 22}
	}
	tests := []struct {
		name  string
		found Sessions
		want  []string // ids of the sessions or hops that survive
		hops  bool
	}{
		{"session", Sessions{Sessions: []Session{
			good("a", "one", "x_y.internal"), good("a", "two", "web2"),
			{ID: "b", Name: "b", Address: "web3", User: "u", Port: 22, Jump: []string{"a"}},
		}}, []string{"a#2", "b"}, false},
		{"hop after refused session", Sessions{
			Sessions: []Session{
				good("a", "one", "x_y.internal"),
				{ID: "b", Name: "b", Address: "web3", User: "u", Port: 22, Jump: []string{"a"}},
			},
			Hops: []Session{good("a", "hop", "hop1")},
		}, []string{"a#2"}, true},
		{"refused first hop", Sessions{
			Sessions: []Session{{ID: "b", Name: "b", Address: "web3", User: "u", Port: 22, Jump: []string{"a"}}},
			Hops:     []Session{good("a", "hop", "x_y.internal"), good("a", "hop2", "hop2")},
		}, []string{"a#2"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := prepare(tt.found, "me")
			list := p.Sessions
			if tt.hops {
				list = p.Hops
			}
			var ids []string
			for _, s := range list {
				ids = append(ids, s.ID)
			}
			if !slices.Equal(ids, tt.want) {
				t.Fatalf("ids = %v, want %v", ids, tt.want)
			}
			var b Session
			for _, s := range p.Sessions {
				if s.ID == "b" {
					b = s
				}
			}
			if b.Via != "" || len(b.Jump) != 0 || !slices.Contains(b.Notes, NoteJumpMissing) {
				t.Errorf("b = %+v, want no jump and %q", b, NoteJumpMissing)
			}
		})
	}
}
