package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"davish/internal/apperr"
)

// Saved credentials (ADR 0045, #279): a user, a login method and a key path,
// kept once and picked when adding or editing a server. Picking one copies it
// into the server, its password or key passphrase included, so the server
// stays on its own: changing or deleting a credential later changes no
// server. The credential's secret is in the keychain under CredentialSecretID.

const credentialsFile = "credentials.json"

// maxCredentials bounds the list; nobody keeps this many.
const maxCredentials = 500

// Credential is one saved login.
type Credential struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	User    string     `json:"user"`
	Auth    AuthMethod `json:"auth"`
	KeyPath string     `json:"keyPath,omitempty"`
	// UpdatedAt (RFC 3339, UTC) is when it was last saved.
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type credentialsFileData struct {
	Credentials []Credential `json:"credentials"`
}

// CredentialSecretID is the keychain "server id" a credential's secret is
// kept under: it cannot be a server's, whose ids are hex.
func CredentialSecretID(id string) string { return "credential:" + id }

// Credentials lists the saved credentials, sorted by name.
func (s *Store) Credentials(_ context.Context) ([]Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.loadCredentials()
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(f.Credentials, func(a, b Credential) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return f.Credentials, nil
}

// SaveCredential adds c (no ID) or replaces the one with c.ID, and keeps
// secret, the password or key passphrase, in the keychain; "" keeps the one
// saved. A credential that logs in with the agent keeps no secret.
func (s *Store) SaveCredential(_ context.Context, c Credential, secret string) (Credential, error) {
	c.Name, c.User, c.KeyPath = strings.TrimSpace(c.Name), strings.TrimSpace(c.User), strings.TrimSpace(c.KeyPath)
	if err := checkCredential(c); err != nil {
		return Credential{}, err
	}
	// The name is listed in plain text: refuse one that is the secret.
	if secret != "" && c.Name == strings.TrimSpace(secret) {
		return Credential{}, apperr.New(apperr.InvalidInput, "the credential's name is its secret")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.loadCredentials()
	if err != nil {
		return Credential{}, err
	}
	at := time.Now().UTC().Format(time.RFC3339)
	c.UpdatedAt = at
	if c.ID == "" {
		if len(f.Credentials) >= maxCredentials {
			return Credential{}, apperr.New(apperr.InvalidInput, "too many saved credentials")
		}
		if c.ID, err = newID(); err != nil {
			return Credential{}, err
		}
		f.Credentials = append(f.Credentials, c)
	} else {
		i := slices.IndexFunc(f.Credentials, func(x Credential) bool { return x.ID == c.ID })
		if i < 0 {
			return Credential{}, apperr.New(apperr.NotFound, "no such credential")
		}
		f.Credentials[i] = c
	}
	if err := s.writeCredentials(f); err != nil {
		return Credential{}, err
	}
	if err := s.keepCredentialSecret(c, secret); err != nil {
		return c, err
	}
	return c, nil
}

// keepCredentialSecret stores secret under the kind c's login needs, and
// removes the kind it no longer needs.
func (s *Store) keepCredentialSecret(c Credential, secret string) error {
	id := CredentialSecretID(c.ID)
	want, other := SecretPassword, SecretPassphrase
	if c.Auth == AuthKey {
		want, other = SecretPassphrase, SecretPassword
	}
	if err := s.secrets.Delete(id, other); err != nil && !errors.Is(err, ErrNoSecret) && s.secrets.Reachable() {
		return err
	}
	if c.Auth == AuthAgent {
		if err := s.secrets.Delete(id, want); err != nil && !errors.Is(err, ErrNoSecret) && s.secrets.Reachable() {
			return err
		}
		return nil
	}
	if secret == "" {
		return nil
	}
	return s.secrets.Set(id, want, secret)
}

// DeleteCredential removes a saved credential and its secret. Servers that
// were filled from it keep their own copy.
func (s *Store) DeleteCredential(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.loadCredentials()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(f.Credentials, func(x Credential) bool { return x.ID == id })
	if i < 0 {
		return apperr.New(apperr.NotFound, "no such credential")
	}
	f.Credentials = slices.Delete(f.Credentials, i, i+1)
	if err := s.writeCredentials(f); err != nil {
		return err
	}
	return s.secrets.Forget(CredentialSecretID(id))
}

// CredentialHasSecret reports whether a password or passphrase is saved for
// the credential, for the list's "saved" mark.
func (s *Store) CredentialHasSecret(id string) bool {
	pw, pp, err := s.secrets.Saved(CredentialSecretID(id))
	return err == nil && (pw || pp)
}

// UseCredential copies the credential's secret into the server's own
// keychain entry, as the server's login needs it, so the server logs in
// without the credential from then on. A credential without a secret, or a
// login that needs none, copies nothing.
func (s *Store) UseCredential(ctx context.Context, serverID, credentialID string) error {
	creds, err := s.Credentials(ctx)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(creds, func(x Credential) bool { return x.ID == credentialID })
	if i < 0 {
		return apperr.New(apperr.NotFound, "no such credential")
	}
	c := creds[i]
	kind := SecretPassword
	switch c.Auth {
	case AuthKey:
		kind = SecretPassphrase
	case AuthAgent:
		return nil
	}
	v, err := s.secrets.Get(CredentialSecretID(c.ID), kind)
	if errors.Is(err, ErrNoSecret) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.secrets.Set(serverID, kind, v)
}

// CredentialSecretIDs are the keychain ids of every credential, for the app
// lock to seal again with the servers' (lock.Options.ServerIDs).
func (s *Store) CredentialSecretIDs(ctx context.Context) ([]string, error) {
	creds, err := s.Credentials(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, len(creds))
	for i, c := range creds {
		ids[i] = CredentialSecretID(c.ID)
	}
	return ids, nil
}

func checkCredential(c Credential) error {
	switch {
	case c.Name == "" || len(c.Name) > 64 || strings.ContainsFunc(c.Name, hidesText):
		return apperr.New(apperr.InvalidInput, "a credential needs a name")
	case !ValidUser(c.User):
		return apperr.New(apperr.InvalidInput, "invalid user")
	case c.Auth != AuthAgent && c.Auth != AuthKey && c.Auth != AuthPassword:
		return apperr.New(apperr.InvalidInput, "unknown auth method")
	case c.Auth == AuthKey && c.KeyPath == "":
		return apperr.New(apperr.InvalidInput, "a key login needs the key's path")
	case c.Auth != AuthKey && c.KeyPath != "":
		return apperr.New(apperr.InvalidInput, "only a key login has a key path")
	case len(c.KeyPath) > 4096 || strings.ContainsAny(c.KeyPath, "\x00\n\r"):
		return apperr.New(apperr.InvalidInput, "invalid key path")
	}
	return nil
}

func (s *Store) loadCredentials() (credentialsFileData, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, credentialsFile)) //nolint:gosec // a fixed file of the data folder
	if errors.Is(err, fs.ErrNotExist) {
		return credentialsFileData{Credentials: []Credential{}}, nil
	}
	if err != nil {
		return credentialsFileData{}, fmt.Errorf("read %s: %w", credentialsFile, err)
	}
	var f credentialsFileData
	if err := json.Unmarshal(data, &f); err != nil {
		return credentialsFileData{}, apperr.Wrap(apperr.StoreCorrupt, "credentials.json is not valid JSON", err)
	}
	if f.Credentials == nil {
		f.Credentials = []Credential{}
	}
	return f, nil
}

func (s *Store) writeCredentials(f credentialsFileData) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", credentialsFile, err)
	}
	return writeAtomic(s.dir, credentialsFile, data)
}
