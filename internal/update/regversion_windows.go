package update

import (
	"log/slog"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// uninstallKey is where the per-user installer registers Davish
// (UNINST_KEY in build/windows/installer/wails_tools.nsh).
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Tran Huu DangDavish`

// setInstalledVersion writes version into the installer's entry, so Windows
// Settings → Apps shows it, when that entry is for the app at exe.
func setInstalledVersion(exe, version string, log *slog.Logger) {
	k, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return // a portable copy: nothing registered
	}
	defer k.Close() //nolint:errcheck // nothing to do
	icon, _, err := k.GetStringValue("DisplayIcon")
	if err != nil || !strings.EqualFold(filepath.Clean(strings.Trim(icon, `"`)), filepath.Clean(exe)) {
		return
	}
	if err := k.SetStringValue("DisplayVersion", version); err != nil {
		log.Warn("cannot record the installed version", "err", err)
	}
}
