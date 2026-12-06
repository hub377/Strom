//go:build !darwin && !(linux && (amd64 || arm64))

package platform

// No atomic exclusive rename is used on this platform: the generic one.
func renameNoReplace(src, dst string) error { return renameNoReplaceGeneric(src, dst) }

// exclusiveRename reports whether renames here are atomic and exclusive.
const exclusiveRename = false
