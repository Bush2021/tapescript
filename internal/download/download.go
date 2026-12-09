// Package download fetches a file over HTTP into place, checking its size
// and SHA-256, and resumes a download stopped before.
package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"strconv"
)

// File is a file to fetch.
type File struct {
	URL    string
	Size   int64
	SHA256 string
}

// ErrCorrupt is returned when what arrived is not the file.
var ErrCorrupt = errors.New("the download is corrupt")

// ErrStatus is the server answering with anything but the file.
var ErrStatus = errors.New("download: the server sent no file")

// Fetch downloads f to path, calling progress with the share done, from 0
// to 1. The bytes go to path+".part" first, which a later Fetch resumes,
// and path appears only once they are checked.
func Fetch(ctx context.Context, client *http.Client, f File, path string, progress func(float64)) error {
	part := path + ".part"
	h := sha256.New()
	have, err := hashPart(part, h)
	if err != nil {
		return err
	}
	if have > f.Size {
		os.Remove(part)
		h.Reset()
		have = 0
	}
	if have < f.Size {
		if have, err = fetch(ctx, client, f, part, have, h, progress); err != nil {
			return err
		}
	}
	if have != f.Size || hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
		os.Remove(part)
		return ErrCorrupt
	}
	progress(1)
	return os.Rename(part, path)
}

// hashPart hashes what an earlier download left in part.
func hashPart(part string, h hash.Hash) (int64, error) {
	file, err := os.Open(part)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer file.Close()
	return io.Copy(h, file)
}

func fetch(ctx context.Context, client *http.Client, f File, part string, have int64, h hash.Hash, progress func(float64)) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return have, err
	}
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	resp, err := client.Do(req)
	if err != nil {
		return have, err
	}
	defer resp.Body.Close()
	flag := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	switch {
	case resp.StatusCode == http.StatusPartialContent && have > 0:
	case resp.StatusCode == http.StatusOK:
		// The server sends the whole file.
		flag = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		h.Reset()
		have = 0
	default:
		return have, fmt.Errorf("%w: %s", ErrStatus, resp.Status)
	}
	out, err := os.OpenFile(part, flag, 0o644)
	if err != nil {
		return have, err
	}
	buf := make([]byte, 1<<20)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				out.Close()
				return have, err
			}
			h.Write(buf[:n])
			have += int64(n)
			progress(float64(have) / float64(f.Size))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			return have, rerr
		}
	}
	return have, out.Close()
}
