package app

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"testing"

	"tapescript/internal/download"
	"tapescript/internal/engine"
	"tapescript/internal/transcript"
	"tapescript/locales"
)

func TestErrorText(t *testing.T) {
	denied := &fs.PathError{Op: "open", Path: "a.srt", Err: os.ErrPermission}
	offline := &url.Error{Op: "Get", URL: "https://example.com", Err: &net.OpError{Op: "dial", Err: errors.New("refused")}}
	for _, c := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%w: %w", transcript.ErrWrite, denied), locales.ErrorSave(locales.ErrorPermission())},
		{fmt.Errorf("%w: x", engine.ErrModel), locales.ErrorModel()},
		{fmt.Errorf("%w: x", engine.ErrRuntime), locales.ErrorRuntime()},
		{&fs.PathError{Op: "open", Path: "a.mp3", Err: os.ErrNotExist}, locales.ErrorMissing()},
		{offline, locales.ErrorOffline()},
		{fmt.Errorf("%w: 404 Not Found", download.ErrStatus), locales.ErrorServer()},
		{errors.New("odd"), "odd"},
	} {
		if got := errorText(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
}
