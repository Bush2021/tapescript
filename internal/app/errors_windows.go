package app

import (
	"errors"
	"syscall"
)

// diskFull says err is a disk with no room left.
func diskFull(err error) bool {
	var n syscall.Errno
	// ERROR_HANDLE_DISK_FULL and ERROR_DISK_FULL.
	return errors.As(err, &n) && (n == 39 || n == 112)
}
