//go:build !windows && !darwin

package paste

import "errors"

// Text types text into the program in front.
func Text(text string, o Options) error { return errors.ErrUnsupported }

// Front is 0: which window is in front is not known.
func Front() uint64 { return 0 }
