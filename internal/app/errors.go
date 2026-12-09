package app

import (
	"errors"
	"net"
	"os"

	"tapescript/internal/download"
	"tapescript/locales"
)

// explain says why err happened in the user's words, or in its own when
// it is none the app knows. The log keeps the whole error.
func explain(err error) string {
	var ne net.Error
	switch {
	case diskFull(err):
		return locales.ErrorDiskFull()
	case errors.Is(err, os.ErrPermission):
		return locales.ErrorPermission()
	case errors.Is(err, os.ErrNotExist):
		return locales.ErrorMissing()
	case errors.Is(err, download.ErrStatus):
		return locales.ErrorServer()
	case errors.As(err, &ne):
		return locales.ErrorOffline()
	}
	return err.Error()
}
