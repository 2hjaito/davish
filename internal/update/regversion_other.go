//go:build !windows

package update

import "log/slog"

// setInstalledVersion is for Windows' list of installed apps.
func setInstalledVersion(string, string, *slog.Logger) {}
