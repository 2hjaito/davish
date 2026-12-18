//go:build !windows && !linux

package rdp

import "davish/internal/apperr"

func start(Plan) error {
	return apperr.New(apperr.RDPUnsupported, "Remote Desktop launch is not supported on this computer")
}
