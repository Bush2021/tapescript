//go:build !windows

package main

// usePortableData does nothing: a folder inside a macOS app bundle would
// break its signature, so only Windows copies are portable.
func usePortableData() bool { return false }
