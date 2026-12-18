//go:build windows

package rdp

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"

	"davish/internal/apperr"
)

var (
	modadvapi32     = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW  = modadvapi32.NewProc("CredWriteW")
	procCredReadW   = modadvapi32.NewProc("CredReadW")
	procCredDeleteW = modadvapi32.NewProc("CredDeleteW")
	procCredFree    = modadvapi32.NewProc("CredFree")
)

const (
	credTypeDomainPassword  = 2
	credPersistLocalMachine = 2
)

// credentialW matches the Windows CREDENTIALW structure.
type credentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// applyCred writes or deletes target only when DecideCred says the entry
// is missing or was written by Davish. A user's own mstsc entry is left as it is.
func applyCred(target, user, password string) error {
	found, comment, err := readCredComment(target)
	if err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot read the Remote Desktop credential", err)
	}
	switch DecideCred(found, comment, password != "") {
	case CredWrite:
		return writeCred(target, user, password)
	case CredDelete:
		deleteCred(target)
	}
	return nil
}

func forget(target string) {
	_ = applyCred(target, "", "")
}

// readCredComment reports the Comment of target. The password blob is not read.
func readCredComment(target string) (bool, string, error) {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return false, "", err
	}
	var cred *credentialW
	r, _, callErr := procCredReadW.Call(
		uintptr(unsafe.Pointer(t)), //nolint:gosec // CredReadW of a TERMSRV name
		credTypeDomainPassword,
		0,
		uintptr(unsafe.Pointer(&cred)), //nolint:gosec // out pointer for the credential
	)
	if r == 0 {
		if errors.Is(callErr, windows.ERROR_NOT_FOUND) {
			return false, "", nil
		}
		return false, "", callErr
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred))) //nolint:errcheck,gosec // CredFree of the block CredReadW returned
	if cred.Comment == nil {
		return true, "", nil
	}
	return true, windows.UTF16PtrToString(cred.Comment), nil
}

// writeCred stores the password for mstsc. The blob is the UTF-16 password.
// It is not written to a file and not passed as a process argument.
// Comment is CredComment, so a later delete can tell this entry from one
// the user saved in Remote Desktop.
func writeCred(target, user, password string) error {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot store the Remote Desktop password", err)
	}
	u, err := windows.UTF16PtrFromString(user)
	if err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot store the Remote Desktop password", err)
	}
	c, err := windows.UTF16PtrFromString(CredComment)
	if err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot store the Remote Desktop password", err)
	}
	chars, err := windows.UTF16FromString(password)
	if err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot store the Remote Desktop password", err)
	}
	// UTF16FromString includes a trailing NUL. The blob length excludes it.
	// PlanFor already refuses a password longer than 1024 bytes.
	if len(chars) < 2 || len(chars) > 1025 {
		return apperr.New(apperr.InvalidInput, "password cannot be stored")
	}
	n := (len(chars) - 1) * 2
	var blob *byte
	if n > 0 {
		blob = (*byte)(unsafe.Pointer(&chars[0])) //nolint:gosec // UTF-16 bytes of the password, not a path
	}
	cred := credentialW{
		Type:               credTypeDomainPassword,
		TargetName:         t,
		Comment:            c,
		CredentialBlobSize: uint32(n), //nolint:gosec // n is at most 2048; PlanFor caps the password
		CredentialBlob:     blob,
		Persist:            credPersistLocalMachine,
		UserName:           u,
	}
	r, _, callErr := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0) //nolint:gosec // CredWriteW; the password stays in this struct
	if r == 0 {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot store the Remote Desktop password", callErr)
	}
	return nil
}

func deleteCred(target string) {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return
	}
	_, _, _ = procCredDeleteW.Call(uintptr(unsafe.Pointer(t)), credTypeDomainPassword, 0) //nolint:gosec // CredDeleteW of a TERMSRV name Davish wrote
}
