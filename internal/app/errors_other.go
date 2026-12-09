//go:build !windows

package app

import (
	"errors"
	"syscall"
)

// diskFull says err is a disk with no room left.
func diskFull(err error) bool { return errors.Is(err, syscall.ENOSPC) }
