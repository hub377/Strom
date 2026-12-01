//go:build darwin

package mind

// DefaultMetadata returns the Spotlight-backed implementation.
func DefaultMetadata() Metadata { return mdlsMeta{run: execRunner} }

const richText = true
