//go:build !darwin

package fsapi

// isEjectableMount: ejecting is macOS-only (/api/eject answers 501
// elsewhere), so no volume is reported as ejectable.
func isEjectableMount(p string) bool { return false }
