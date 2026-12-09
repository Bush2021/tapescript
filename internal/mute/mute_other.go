//go:build !windows && !darwin

package mute

import "errors"

// Mute mutes the default output device.
func Mute() (restore func(), err error) { return func() {}, errors.ErrUnsupported }
