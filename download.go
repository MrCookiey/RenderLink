package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func archiveDownload(client *http.Client, addr, file, digest string, size int64) error {
	if size <= 0 || size > 64<<30 {
		return errors.New("Unexpected download size")
	}
	f, e := os.OpenFile(file, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	offset, e := f.Seek(0, io.SeekEnd)
	if e != nil {
		return e
	}
	if offset > size {
		if e = f.Truncate(0); e != nil {
			return e
		}
		offset = 0
	}
	if offset < size {
		req, e := http.NewRequest("GET", addr, nil)
		if e != nil {
			return e
		}
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		r, e := client.Do(req)
		if e != nil {
			return e
		}
		defer r.Body.Close()
		switch {
		case r.StatusCode == 200:
			offset = 0
			if e = f.Truncate(0); e != nil {
				return e
			}
		case r.StatusCode == 206 && strings.HasPrefix(r.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", offset)):
		default:
			return errors.New("Unexpected download response: " + r.Status)
		}
		if _, e = f.Seek(offset, io.SeekStart); e != nil {
			return e
		}
		n, e := io.Copy(io.MultiWriter(f, &progress{total: size, done: offset}), io.LimitReader(r.Body, size-offset+1))
		if e != nil || offset+n != size {
			return errors.New("Incomplete download. Retry Install to resume.")
		}
	}
	if _, e = f.Seek(0, 0); e != nil {
		return e
	}
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return e
	}
	if fmt.Sprintf("sha256:%x", h.Sum(nil)) != digest {
		f.Close()
		os.Remove(file)
		return errors.New("Integrity check failed. Retry Install.")
	}
	return f.Close()
}
func downloadClient() *http.Client {
	return &http.Client{Timeout: 2 * time.Hour, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 8 {
			return errors.New("Unexpected redirect")
		}
		return nil
	}}
}
