//go:build linux || windows

package rdp

import "davish/internal/apperr"

// launchErr wraps a failure to start the client. Only the systems that
// launch one use it; macOS is refused before anything starts.
func launchErr(err error) error {
	if err == nil {
		return nil
	}
	return apperr.Wrap(apperr.Internal, "cannot start Remote Desktop", err)
}
