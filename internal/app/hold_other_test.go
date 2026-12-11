//go:build !windows

package app

import "testing"

func holdFile(t *testing.T, path string) func() {
	t.Skip("only Windows holds files from other programs")
	return func() {}
}
