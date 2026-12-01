//go:build !darwin

package mind

// DefaultMetadata returns the portable implementation (plain text only).
func DefaultMetadata() Metadata { return plainMeta{} }

const richText = false
