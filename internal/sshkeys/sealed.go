package sshkeys

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"golang.org/x/crypto/ssh"

	"davish/internal/apperr"
	"davish/internal/keyfile"
)

// SealedLocal is a key of dir sealed into a .davishkey file (ADR 0058):
// the file's bytes, the six-word code that opens it and the key's
// fingerprint. The code is for the screen only.
type SealedLocal struct {
	File        []byte
	Code        []string
	Fingerprint string
}

// SealLocal seals the private key dir/name for carrying to another device
// by cable. It reads the file through an os.Root, so a link in its place
// cannot point it elsewhere. An encrypted key stays encrypted inside.
func SealLocal(dir, name string) (SealedLocal, error) {
	if !validName(name) {
		return SealedLocal{}, apperr.New(apperr.InvalidInput, "not a key file name")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return SealedLocal{}, apperr.Wrap(apperr.FSPermissionDenied, "cannot open ~/.ssh", err)
	}
	defer root.Close() //nolint:errcheck // read-only
	data, err := root.ReadFile(name)
	if err != nil {
		return SealedLocal{}, apperr.Wrap(apperr.ConnKeyUnreadable, "cannot read the key", err)
	}
	defer clear(data)
	if len(data) > MaxImport {
		return SealedLocal{}, apperr.New(apperr.ConnKeyUnreadable, "the file is too large for a private key")
	}
	fp, err := fingerprintOf(data)
	if err != nil {
		return SealedLocal{}, err
	}
	code, err := keyfile.NewCode()
	if err != nil {
		return SealedLocal{}, apperr.Wrap(apperr.Internal, "cannot make the code", err)
	}
	file, err := keyfile.Seal(name, data, fp, code, keyfile.DefaultParams)
	if err != nil {
		return SealedLocal{}, apperr.Wrap(apperr.Internal, "cannot seal the key", err)
	}
	return SealedLocal{File: file, Code: code, Fingerprint: fp}, nil
}

// fingerprintOf is the SHA256 fingerprint of a private key's public half,
// read without its passphrase when it has one.
func fingerprintOf(private []byte) (string, error) {
	raw, err := ssh.ParseRawPrivateKey(private)
	var missing *ssh.PassphraseMissingError
	switch {
	case errors.As(err, &missing) && missing.PublicKey != nil:
		return ssh.FingerprintSHA256(missing.PublicKey), nil
	case err != nil:
		return "", apperr.New(apperr.ConnKeyUnreadable, "not a private key Davish can read")
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		return "", apperr.New(apperr.ConnKeyUnreadable, "not a private key Davish can read")
	}
	return ssh.FingerprintSHA256(signer.PublicKey()), nil
}

// ErrFingerprintMismatch means the key in a sealed file is not the one its
// header names: the file is refused and nothing is written.
var ErrFingerprintMismatch = apperr.New(apperr.ConnKeyUnreadable, "the key in the file is not the one it names")

// ImportOpened saves a key taken out of a sealed file into dir under its
// own name, or name-2, name-3… when that is taken, after checking it is
// the key the header named.
func ImportOpened(dir string, o keyfile.Opened) (LocalKey, error) {
	fp, err := fingerprintOf(o.Key)
	if err != nil {
		return LocalKey{}, err
	}
	if fp != o.Fingerprint {
		return LocalKey{}, ErrFingerprintMismatch
	}
	name := o.Name
	if !validName(name) {
		name = "id_from_file"
	}
	return ImportLocalFree(dir, name, o.Key)
}

// ImportLocalFree is ImportLocal under name, or the first of name-2 …
// name-20 that is free.
func ImportLocalFree(dir, name string, private []byte) (LocalKey, error) {
	for i := 1; i <= 20; i++ {
		try := name
		if i > 1 {
			try = name + "-" + strconv.Itoa(i)
		}
		k, err := ImportLocal(dir, try, private)
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == apperr.FSExists {
			continue
		}
		return k, err
	}
	return LocalKey{}, fmt.Errorf("sshkeys: no free name for %s", name)
}
