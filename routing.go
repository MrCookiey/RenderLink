package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type modelRequest struct{ URL, Category string }
type modelTask struct {
	modelRequest
	dst, hash string
}

const transferPath = "/_renderlink/models"

var segment = regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*$")

func prepareTask(m modelRequest) (modelTask, error) {
	var t modelTask
	u, e := url.Parse(m.URL)
	bad := errors.New("Use a public Hugging Face .safetensors link and a supported folder.")
	if e != nil || u.Scheme != "https" || u.Host != "huggingface.co" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !categories[m.Category] {
		return t, bad
	}
	parts := strings.Split(strings.TrimPrefix(u.Path, "/"), "/")
	if len(parts) < 5 || parts[2] != "resolve" {
		return t, bad
	}
	for _, v := range parts {
		if !segment.MatchString(v) || strings.HasSuffix(v, ".") {
			return t, bad
		}
	}
	name := parts[len(parts)-1]
	if !filename.MatchString(name) {
		return t, bad
	}
	for _, f := range wanFiles {
		if name == f.name {
			if m.Category != f.folder {
				return t, bad
			}
			t.hash = f.hash
		}
	}
	t.modelRequest = m
	t.dst, e = modelPath(m.URL, strings.Repeat("0", 64), m.Category)
	return t, e
}

// Ask the original repository for the file digest before following any CDN redirect.
func remoteHash(addr string) (string, error) {
	c := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, e := c.Head(addr)
	if e != nil {
		return "", errors.New("Could not reach Hugging Face")
	}
	defer r.Body.Close()
	if r.StatusCode >= 200 && r.StatusCode < 400 {
		for _, k := range []string{"X-Linked-Etag", "ETag"} {
			h := strings.Trim(r.Header.Get(k), "\"")
			if b, err := hex.DecodeString(h); err == nil && len(b) == 32 {
				return h, nil
			}
		}
	}
	return "", errors.New("No public SHA-256 available. Check the link or use the Windows manual form")
}

var transferMessage string
var transferring bool

func transferPC(w http.ResponseWriter, items []modelRequest) {
	if len(items) > 0 {
		if len(items) > 16 {
			http.Error(w, "Select up to 16 files.", 400)
			return
		}
		tasks := []modelTask{}
		for _, m := range items {
			t, e := prepareTask(m)
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			tasks = append(tasks, t)
		}
		if !job(func() error {
			mu.Lock()
			transferring = true
			transferMessage = "Checking files…"
			note = transferMessage
			mu.Unlock()
			result := "Complete. Existing files were kept. Refresh ComfyUI."
			defer func() { mu.Lock(); transferring = false; transferMessage = result; note = result; mu.Unlock() }()
			for _, t := range tasks {
				st, e := os.Lstat(t.dst)
				if e == nil && st.Mode().IsRegular() && st.Size() > 0 {
					continue
				}
				name := t.URL[strings.LastIndex(t.URL, "/")+1:]
				resultFail := "Could not install " + name + ". Check disk space, URL and permissions."
				if !os.IsNotExist(e) {
					result = resultFail
					return nil
				}
				message("Checking " + name)
				if t.hash == "" {
					t.hash, e = remoteHash(t.URL)
					if e != nil {
						result = name + " — " + e.Error()
						return nil
					}
				}
				if e = downloadModel(t.URL, t.hash, t.Category); e != nil {
					result = resultFail
					if strings.Contains(e.Error(), "checksum") {
						result = name + " — transfer or checksum failed."
					}
					return nil
				}
			}
			return nil
		}) {
			http.Error(w, "Windows is busy. Retry after the current download.", 409)
			return
		}
	}
	mu.Lock()
	defer mu.Unlock()
	msg := transferMessage
	if transferring && strings.HasPrefix(note, "Downloading •") {
		msg = note
	}
	json.NewEncoder(w).Encode(map[string]any{"busy": busy || stopping, "message": msg})
}
func transferControl(w http.ResponseWriter, r *http.Request, p Pair, items []modelRequest) {
	if host {
		transferPC(w, items)
		return
	}
	if !valid(p) {
		http.Error(w, "Pair with Windows first.", 409)
		return
	}
	b, _ := json.Marshal(items)
	req, e := http.NewRequestWithContext(r.Context(), "POST", endpoint(p)+transferPath, bytes.NewReader(b))
	if e != nil {
		http.Error(w, "Check PC address.", 400)
		return
	}
	req.Header.Set("X-RenderLink", p.Token)
	req.Header.Set("X-RenderLink-Catalog", "models")
	res, e := client(p).Do(req)
	if e != nil {
		http.Error(w, "Windows unavailable.", 502)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 409 && res.StatusCode != 400 {
		http.Error(w, "Check pairing and update both apps to RC6.", 502)
		return
	}
	w.WriteHeader(res.StatusCode)
	io.Copy(w, io.LimitReader(res.Body, 4096))
}
