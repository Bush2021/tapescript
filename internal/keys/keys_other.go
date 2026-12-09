//go:build !windows && !darwin

package keys

func held(string) func() bool { return nil }
