//go:build windows

package rdp

import (
	"os/exec"

	"davish/internal/apperr"
)

func start(p Plan) error {
	if p.CredPass != "" {
		if err := writeCred(p.CredTarget, p.CredUser, p.CredPass); err != nil {
			return err
		}
	} else if p.CredTarget != "" {
		forget(p.CredTarget)
	}
	mstsc, err := mstscPath()
	if err != nil {
		return err
	}
	// Argv[0] is the logical name "mstsc". The rest is /v: and maybe /f.
	cmd := exec.Command(mstsc, p.Argv[1:]...) //nolint:gosec // fixed client, no shell, no password
	if err := cmd.Start(); err != nil {
		return launchErr(err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func mstscPath() (string, error) {
	p, err := exec.LookPath("mstsc")
	if err != nil {
		return "", apperr.New(apperr.RDPClientMissing, "Remote Desktop Connection (mstsc) was not found")
	}
	return p, nil
}
