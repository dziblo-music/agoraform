//go:build unix

package asset

import "syscall"

// Avoid blocking if a FIFO replaces the regular file between Stat and OpenFile.
const nonblock = syscall.O_NONBLOCK
