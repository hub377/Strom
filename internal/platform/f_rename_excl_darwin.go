package platform

// renameatx_np(fromfd, from, tofd, to, flags) on macOS (xnu syscall 488, as
// in golang.org/x/sys/unix SYS_RENAMEATX_NP) with RENAME_EXCL.
const (
	sysRenameExcl  = 488
	renameExclFlag = 0x4 // RENAME_EXCL
)

var atFdcwd = -2 // AT_FDCWD
