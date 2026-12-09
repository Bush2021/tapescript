//go:build !windows && !darwin

package paste

import "errors"

// Text types text into the program in front.
func Text(text string, o Options) error { return errors.ErrUnsupported }
