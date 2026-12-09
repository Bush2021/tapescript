//go:build !windows

// Package sendto puts the app in Explorer's Send to menu, which hands it
// the files and folders chosen.
package sendto

import "errors"

// Supported says the system has a Send to menu.
const Supported = false

// Enabled says the menu has the shortcut called name.
func Enabled(name string) bool { return false }

// Enable adds a shortcut called name to the running executable.
func Enable(name string) error { return errors.ErrUnsupported }

// Disable removes the shortcut called name.
func Disable(name string) error { return nil }
