package rdp

import (
	"runtime"

	"davish/internal/apperr"
)

// Launch starts the system Remote Desktop client for req. A saved password
// is handed to the client off the command line: Credential Manager on
// Windows, stdin on Linux. macOS is refused rather than launched unsafely.
func Launch(req Request) error {
	p, err := PlanFor(req, runtime.GOOS)
	if err != nil {
		return err
	}
	if err := start(p); err != nil {
		return err
	}
	return nil
}

// Forget removes a Windows TERMSRV credential for host:port, so a deleted
// or renamed server does not leave its password for mstsc. It does nothing
// on other systems. A missing credential is not an error.
func Forget(host string, port int) {
	forget(CredTarget(host, port))
}

func launchErr(err error) error {
	if err == nil {
		return nil
	}
	return apperr.Wrap(apperr.Internal, "cannot start Remote Desktop", err)
}
