package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func base() string {
	d, _ := os.UserCacheDir()
	return filepath.Join(d, "RenderLink", "ComfyUI_windows_portable")
}
func root() string {
	if !host {
		return ""
	}
	b, _ := os.ReadFile(path("folder"))
	for _, s := range []string{string(b), base(), `C:\AI\ComfyUI_windows_portable`, `C:\ComfyUI_windows_portable`} {
		if exists(s) {
			return s
		}
	}
	return base()
}
func exists(s string) bool {
	if !filepath.IsAbs(s) {
		return false
	}
	for _, f := range []string{"python_embeded/python.exe", "ComfyUI/main.py"} {
		i, e := os.Stat(filepath.Join(s, f))
		if e != nil || !i.Mode().IsRegular() {
			return false
		}
	}
	return true
}
func start(s string) error {
	if s == "" {
		s = root()
	}
	s = strings.Trim(s, " \"")
	if !exists(s) {
		return errors.New("Choose the portable folder containing python_embeded and ComfyUI.")
	}
	if c, e := net.DialTimeout("tcp", "127.0.0.1:8188", time.Second); e == nil {
		c.Close()
		return errors.New("Port 8188 already in use. If CUDA is ready you can pair now.")
	}
	if e := os.WriteFile(path("folder"), []byte(s), 0600); e != nil {
		return e
	}
	log, e := os.Create(path("comfy.log"))
	if e != nil {
		return e
	}
	defer log.Close()
	cmd := exec.Command(filepath.Join(s, "python_embeded", "python.exe"), "-s", "ComfyUI/main.py", "--windows-standalone-build", "--listen", "127.0.0.1", "--port", "8188", "--disable-auto-launch")
	cmd.Dir = s
	cmd.Stdout = log
	cmd.Stderr = log
	mu.Lock()
	defer mu.Unlock()
	if child != nil {
		return errors.New("Already starting. Check " + path("comfy.log"))
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	child = cmd
	note = "ComfyUI started. Log in " + path("comfy.log")
	go func() {
		cmd.Wait()
		mu.Lock()
		defer mu.Unlock()
		child = nil
		note = "ComfyUI exited. Check your NVIDIA driver and " + path("comfy.log")
	}()
	return nil
}

type progress struct {
	total, done int64
	last        time.Time
}

func (p *progress) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if time.Since(p.last) > time.Second {
		message(fmt.Sprintf("Downloading ComfyUI • %d of %d MB", p.done/1000000, p.total/1000000))
		p.last = time.Now()
	}
	return len(b), nil
}
func get(addr string) (*http.Response, error) {
	c := http.Client{Timeout: 2 * time.Hour, CheckRedirect: func(r *http.Request, v []*http.Request) error {
		if r.URL.Scheme != "https" || len(v) > 8 {
			return errors.New("Unexpected redirect")
		}
		return nil
	}}
	r, e := c.Get(addr)
	if e != nil {
		return nil, e
	}
	if r.StatusCode != 200 {
		r.Body.Close()
		return nil, errors.New(r.Status)
	}
	return r, nil
}
func install() error {
	if exists(base()) {
		return start(base())
	}
	message("Checking the official ComfyUI release…")
	r, e := get("https://api.github.com/repos/Comfy-Org/ComfyUI/releases/latest")
	if e != nil {
		return e
	}
	defer r.Body.Close()
	var rel struct {
		Assets []struct {
			Name, Digest, Browser_download_url string
			Size                               int64
		}
	}
	if e = json.NewDecoder(r.Body).Decode(&rel); e != nil {
		return e
	}
	for _, a := range rel.Assets {
		if !strings.EqualFold(a.Name, "ComfyUI_windows_portable_nvidia.7z") {
			continue
		}
		if !strings.HasPrefix(a.Digest, "sha256:") || !strings.HasPrefix(a.Browser_download_url, "https://github.com/") {
			break
		}
		parent := filepath.Dir(base())
		if e = os.MkdirAll(parent, 0700); e != nil {
			return e
		}
		tmp, e := os.MkdirTemp(parent, "setup")
		if e != nil {
			return e
		}
		defer os.RemoveAll(tmp)
		archive := filepath.Join(tmp, "package.7z")
		res, e := get(a.Browser_download_url)
		if e != nil {
			return e
		}
		defer res.Body.Close()
		out, e := os.Create(archive)
		if e != nil {
			return e
		}
		h := sha256.New()
		n, e := io.Copy(io.MultiWriter(out, h, &progress{total: a.Size}), io.LimitReader(res.Body, a.Size+1))
		ce := out.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if n != a.Size || fmt.Sprintf("sha256:%x", h.Sum(nil)) != a.Digest {
			return errors.New("Download integrity check failed. Please retry.")
		}
		message("Verified • extracting ComfyUI…")
		tar := filepath.Join(os.Getenv("SystemRoot"), "System32", "tar.exe")
		z := filepath.Join(os.Getenv("ProgramFiles"), "7-Zip", "7z.exe")
		cmd := exec.Command(tar, "-xf", archive, "-C", tmp)
		if _, e := os.Stat(z); e == nil {
			cmd = exec.Command(z, "x", archive, "-o"+tmp, "-y")
		}
		if e = cmd.Run(); e != nil {
			return errors.New("Extraction failed. Check disk space or install 7-Zip and retry.")
		}
		unpack := filepath.Join(tmp, "ComfyUI_windows_portable")
		if !exists(unpack) {
			return errors.New("Unexpected package layout. Use manual installation.")
		}
		if e = os.Rename(unpack, base()); e != nil {
			return e
		}
		return start(base())
	}
	return errors.New("Verified NVIDIA package unavailable. Use the manual download link.")
}
