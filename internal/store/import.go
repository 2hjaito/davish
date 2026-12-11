package store

import (
	"context"
	"errors"
	"regexp"
	"slices"

	"davish/internal/apperr"
)

// importID is what an imported server's ID may look like: the IDs this app
// makes (16 hex characters) and UUIDs. The ID ends up in keychain entry
// names and in setting keys, so a file does not get to choose anything else.
var importID = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

// ValidID reports whether id may name a server that arrives from a file.
func ValidID(id string) bool { return importID.MatchString(id) }

// CheckImport says whether srv, with the ID it carries, would be accepted by
// ApplyImport. An import uses it to list what it cannot take before it
// changes anything.
func CheckImport(srv Server) error {
	if !ValidID(srv.ID) {
		return apperr.New(apperr.InvalidInput, "server id is not valid")
	}
	return Check(srv)
}

// ApplyImport writes a batch from an import in one step: it removes the
// servers in remove, then adds or replaces those in put by ID, keeping the
// UpdatedAt and Version they carry. Either all of it is written or none.
//
// A replaced server keeps the Distro found on this machine, and keeps its
// ProxyTrust only when its proxy command did not change; a command that
// arrives with the file is never trusted (ADR 0031). A removed server loses
// its keychain secrets, as in Delete. Servers that jumped through a removed
// one connect directly.
func (s *Store) ApplyImport(ctx context.Context, put []Server, remove []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	prepared := make([]Server, 0, len(put))
	for _, srv := range put {
		srv = normalize(srv)
		if !ValidID(srv.ID) {
			return apperr.New(apperr.InvalidInput, "server id is not valid")
		}
		if err := validate(srv); err != nil {
			return err
		}
		prepared = append(prepared, srv)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	f.Servers = slices.DeleteFunc(f.Servers, func(x Server) bool { return slices.Contains(remove, x.ID) })
	for _, srv := range prepared {
		i := slices.IndexFunc(f.Servers, func(x Server) bool { return x.ID == srv.ID })
		if i < 0 {
			srv.ProxyTrust = ""
			f.Servers = append(f.Servers, srv)
			continue
		}
		srv.Distro = f.Servers[i].Distro
		srv.ProxyTrust = proxyTrust(&f.Servers[i], srv)
		f.Servers[i] = srv
	}
	// A jump that points at nothing connects directly.
	ids := make(map[string]bool, len(f.Servers))
	for _, x := range f.Servers {
		ids[x.ID] = true
	}
	for i := range f.Servers {
		if j := f.Servers[i].JumpID; j != "" && !ids[j] {
			f.Servers[i].JumpID = ""
		}
	}
	if err := s.write(f); err != nil {
		return err
	}
	var errs []error
	for _, id := range remove {
		if err := s.secrets.DeleteAll(id); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// RemoveKeepSecrets takes the servers ids out of servers.json in one write,
// as a deletion that arrives by sync does, and leaves their saved passwords
// in the keychain: sync's Undo brings a server back with them, and sync
// removes them after 30 days. Servers that jumped through one of them
// connect directly. An id that is not there is skipped.
func (s *Store) RemoveKeepSecrets(ctx context.Context, ids []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	n := len(f.Servers)
	f.Servers = slices.DeleteFunc(f.Servers, func(x Server) bool { return slices.Contains(ids, x.ID) })
	if len(f.Servers) == n {
		return nil
	}
	for j := range f.Servers {
		if slices.Contains(ids, f.Servers[j].JumpID) {
			f.Servers[j].JumpID = ""
		}
	}
	return s.write(f)
}
