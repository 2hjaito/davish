package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"davish/internal/apperr"
)

// A saved credential fills a server: its password is copied into the
// server's own keychain entry, and stays there when the credential changes
// or goes. Nothing secret is in credentials.json.
func TestCredentialFillsAServer(t *testing.T) {
	ctx := context.Background()
	s, _, dir := newTestStore(t)
	c, err := s.SaveCredential(ctx, Credential{Name: "deploy on web", User: "deploy", Auth: AuthPassword}, "s3cret-pw")
	if err != nil {
		t.Fatal(err)
	}
	if c.ID == "" || !s.CredentialHasSecret(c.ID) {
		t.Fatalf("saved = %+v", c)
	}
	data, _ := os.ReadFile(filepath.Join(dir, credentialsFile)) //nolint:gosec // the test's own temp dir
	if strings.Contains(string(data), "s3cret-pw") {
		t.Fatal("the password reached credentials.json")
	}

	srv, err := s.Save(ctx, Server{Name: "web", Host: "203.0.113.7", Port: 22, User: c.User, Auth: c.Auth})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UseCredential(ctx, srv.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	if pw, err := s.secrets.Get(srv.ID, SecretPassword); err != nil || pw != "s3cret-pw" {
		t.Fatalf("server password = %q, %v", pw, err)
	}

	// Changing the credential's password changes no server.
	if _, err := s.SaveCredential(ctx, Credential{ID: c.ID, Name: c.Name, User: c.User, Auth: AuthPassword}, "new-pw"); err != nil {
		t.Fatal(err)
	}
	if pw, _ := s.secrets.Get(srv.ID, SecretPassword); pw != "s3cret-pw" {
		t.Fatalf("server password after the change = %q", pw)
	}
	// Deleting it neither.
	if err := s.DeleteCredential(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if pw, _ := s.secrets.Get(srv.ID, SecretPassword); pw != "s3cret-pw" {
		t.Fatal("deleting the credential took the server's password")
	}
	if s.CredentialHasSecret(c.ID) {
		t.Fatal("the credential's secret stayed")
	}
	if list, _ := s.Credentials(ctx); len(list) != 0 {
		t.Fatalf("list = %+v", list)
	}
}

// A key credential keeps the key's passphrase; switching to the agent drops
// any secret; empty keeps the one saved.
func TestCredentialSecretFollowsTheLogin(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	c, err := s.SaveCredential(ctx, Credential{Name: "key", User: "root", Auth: AuthKey, KeyPath: "~/.ssh/id_ed25519"}, "pp")
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.secrets.Get(CredentialSecretID(c.ID), SecretPassphrase); v != "pp" {
		t.Fatalf("passphrase = %q", v)
	}
	c.Name = "key renamed"
	if c, err = s.SaveCredential(ctx, c, ""); err != nil || !s.CredentialHasSecret(c.ID) {
		t.Fatalf("an empty secret dropped the saved one: %v", err)
	}
	c.Auth, c.KeyPath = AuthAgent, ""
	if _, err := s.SaveCredential(ctx, c, ""); err != nil {
		t.Fatal(err)
	}
	if s.CredentialHasSecret(c.ID) {
		t.Fatal("an agent credential kept a secret")
	}
	ids, _ := s.CredentialSecretIDs(ctx)
	if len(ids) != 1 || ids[0] != CredentialSecretID(c.ID) {
		t.Fatalf("ids = %v", ids)
	}
}

func TestCredentialChecks(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newTestStore(t)
	for name, c := range map[string]Credential{
		"no name":          {User: "a", Auth: AuthAgent},
		"bad user":         {Name: "x", User: "a b", Auth: AuthAgent},
		"unknown auth":     {Name: "x", User: "a", Auth: "magic"},
		"key without path": {Name: "x", User: "a", Auth: AuthKey},
		"path without key": {Name: "x", User: "a", Auth: AuthPassword, KeyPath: "/k"},
		"newline in path":  {Name: "x", User: "a", Auth: AuthKey, KeyPath: "/k\nx"},
	} {
		var ae *apperr.Error
		if _, err := s.SaveCredential(ctx, c, ""); !errors.As(err, &ae) || ae.Code != apperr.InvalidInput {
			t.Errorf("%s: %v", name, err)
		}
	}
	var ae *apperr.Error
	c := Credential{Name: " hunter2 ", User: "a", Auth: AuthPassword}
	if _, err := s.SaveCredential(ctx, c, "hunter2"); !errors.As(err, &ae) || ae.Code != apperr.InvalidInput {
		t.Errorf("a name that is the password was saved: %v", err)
	} else if strings.Contains(err.Error(), "hunter2") {
		t.Error("the error names the secret")
	}
	if err := s.UseCredential(ctx, "0123456789abcdef", "nope"); err == nil {
		t.Error("an unknown credential was used")
	}
}
