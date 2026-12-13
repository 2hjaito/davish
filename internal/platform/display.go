package platform

// NoDisplay is what Davish says when a Linux run has no graphical session to
// open its window on: GTK would only panic with "failed to init GTK" (#471).
const NoDisplay = "Davish needs a graphical session, and neither DISPLAY nor WAYLAND_DISPLAY is set. " +
	"Start it from your desktop rather than over SSH, a text console or sudo, " +
	"or pass the display through (for example DISPLAY=:0, or WAYLAND_DISPLAY with XDG_RUNTIME_DIR)."

// DisplayKnown reports whether a Linux run has a display to open a window on,
// from getenv (os.Getenv): an X11 DISPLAY or a Wayland WAYLAND_DISPLAY.
func DisplayKnown(getenv func(string) string) bool {
	return getenv("DISPLAY") != "" || getenv("WAYLAND_DISPLAY") != ""
}
