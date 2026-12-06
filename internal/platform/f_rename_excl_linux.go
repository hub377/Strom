//go:build amd64 || arm64

package platform

// renameat2(olddirfd, oldpath, newdirfd, newpath, flags) with RENAME_NOREPLACE.
const renameExclFlag = 0x1 // RENAME_NOREPLACE

var atFdcwd = -100 // AT_FDCWD
