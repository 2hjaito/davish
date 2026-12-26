//go:build !darwin || ios

package transfer

// quarantine has no mark to set outside macOS.
func quarantine(string) error { return nil }
