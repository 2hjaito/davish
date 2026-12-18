//go:build linux

package rdp

import (
	"errors"
	"os/exec"
	"strings"

	"davish/internal/apperr"
)

func start(p Plan) error {
	bin, err := lookClient()
	if err != nil {
		return apperr.New(apperr.RDPClientMissing, "FreeRDP (xfreerdp) is not installed")
	}
	cmd := exec.Command(bin, p.Argv[1:]...) //nolint:gosec // fixed client, no shell, no password in args
	// Always a reader that ends. An inherited pipe that nobody writes to
	// makes FreeRDP wait on its next question.
	cmd.Stdin = strings.NewReader(p.Stdin)
	if err := cmd.Start(); err != nil {
		return launchErr(err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func lookClient() (string, error) {
	var last error
	for _, name := range []string{"xfreerdp", "xfreerdp3", "wlfreerdp"} {
		p, err := exec.LookPath(name)
		if err == nil {
			return p, nil
		}
		last = err
	}
	if last == nil {
		last = errors.New("xfreerdp not found")
	}
	return "", last
}
