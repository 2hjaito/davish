//go:build windows

package rdp

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"davish/internal/apperr"
)

var (
	modadvapi32     = windows.NewLazySystemDLL("advapi32.dll")
	procCredWriteW  = modadvapi32.NewProc("CredWriteW")
	procCredDeleteW = modadvapi32.NewProc("CredDeleteW")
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

// writeCred stores the password for mstsc. The blob is the UTF-16 password.
// It is not written to a file and not passed as a process argument.
func writeCred(target, user, password string) error {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return apperr.Wrap(apperr.KeychainUnavailable, "cannot store the Remote Desktop password", err)
	}
	u, err := windows.UTF16PtrFromString(user)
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

func forget(target string) {
	t, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return
	}
	_, _, _ = procCredDeleteW.Call(uintptr(unsafe.Pointer(t)), credTypeDomainPassword, 0) //nolint:gosec // CredDeleteW of a TERMSRV name
}
