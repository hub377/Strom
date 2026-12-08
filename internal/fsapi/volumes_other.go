//go:build !darwin

package fsapi

// isEjectableMount: ejecting is macOS-only (/api/eject answers 501
// elsewhere), so no volume is reported as ejectable.
func isEjectableMount(p string) bool { return false }

// isHiddenMount: "nobrowse" mounts are a macOS notion; nothing is hidden elsewhere.
func isHiddenMount(p string) bool { return false }

// mountLocality: only macOS reports mount flags here; elsewhere every
// volume counts as this Mac's own disk (tests replace volumeLocality).
func mountLocality(p string) string { return "" }
