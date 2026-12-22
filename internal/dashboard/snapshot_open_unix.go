//go:build unix

package dashboard

import "syscall"

// Refuse a final symlink or a blocking FIFO substituted after Lstat.
const snapshotOpenFlags = syscall.O_NOFOLLOW | syscall.O_NONBLOCK
