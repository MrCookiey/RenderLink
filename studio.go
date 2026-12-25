package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func gpu(w http.ResponseWriter) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "nvidia-smi.exe")
	out, e := hide(exec.CommandContext(ctx, exe, "--query-gpu=utilization.gpu,temperature.gpu,power.draw", "--format=csv,noheader,nounits", "--id=0")).Output()
	if e != nil {
		io.WriteString(w, "[]")
		return
	}
	json.NewEncoder(w).Encode(strings.Split(strings.TrimSpace(string(out)), ", "))
}

var categories = map[string]bool{"frame_interpolation": true, "upscale_models": true, "checkpoints": true, "diffusion_models": true, "vae": true, "loras": true, "text_encoders": true}
var filename = regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*[.]safetensors$")

func modelPath(raw, hash, cat string) (string, error) {
	u, e := url.Parse(raw)
	b, err := hex.DecodeString(hash)
	if e != nil || u.Scheme != "https" || u.Host != "huggingface.co" || u.User != nil || !strings.Contains(u.Path, "/resolve/") || !filename.MatchString(filepath.Base(u.Path)) || err != nil || len(b) != 32 || !categories[cat] {
		return "", errors.New("Use a Hugging Face resolve link to a .safetensors file and its SHA-256 hash.")
	}
	for _, f := range wanFiles {
		if filepath.Base(u.Path) == f.name {
			cat = f.folder
		}
	}
	if !solo && !exists(root()) {
		return "", errors.New("Choose a portable installation first.")
	}
	return filepath.Join(root(), "ComfyUI", "models", cat, filepath.Base(u.Path)), nil
}
func downloadModel(raw, hash, cat string) error {
	dst, e := modelPath(raw, hash, cat)
	if e != nil {
		return e
	}
	if _, e = os.Lstat(dst); !os.IsNotExist(e) {
		return errors.New("Destination exists or inaccessible. No files changed.")
	}
	d := filepath.Dir(dst)
	if e = os.MkdirAll(d, 0700); e != nil {
		return e
	}
	message("Connecting to Hugging Face…")
	r, e := get(raw)
	if e != nil {
		return errors.New("Model unavailable. Check the public download link.")
	}
	defer r.Body.Close()
	tmp, e := os.CreateTemp(d, ".download-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(tmp, h, &progress{total: r.ContentLength}), io.LimitReader(r.Body, (64<<30)+1))
	ce := tmp.Close()
	if e != nil || ce != nil || n > 64<<30 || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), hash) {
		return errors.New("Model transfer or checksum failed. Nothing installed.")
	}
	if e = os.Link(tmp.Name(), dst); e != nil {
		return e
	}
	message("Verified and installed " + filepath.Base(dst) + ". Refresh ComfyUI.")
	return nil
}
func studio(w http.ResponseWriter, r *http.Request, cat, id string) {
	if unavailable || (!solo && !host && !valid(current())) {
		http.Error(w, "Connect first", 409)
		return
	}
	endpoint := r.URL.Path
	method := "GET"
	body := ""
	switch endpoint {
	case "/queue", "/system_stats":
	case "/history":
		endpoint += "?max_items=6"
	case "/models":
		if !categories[cat] {
			http.Error(w, "Unknown category", 400)
			return
		}
		endpoint += "/" + cat
	case "/gpu":
		if solo {
			io.WriteString(w, "[]")
			return
		}
		if host {
			gpu(w)
			return
		}
		endpoint = "/_renderlink/gpu"
	case "/remove":
		if id == "" {
			http.Error(w, "Select job", 400)
			return
		}
		endpoint = "/queue"
		method = "POST"
		b, _ := json.Marshal(map[string][]string{"delete": {id}})
		body = string(b)
	case "/interrupt":
		method = "POST"
		body = "{}"
	default:
		http.NotFound(w, r)
		return
	}
	req, _ := http.NewRequestWithContext(r.Context(), method, local+endpoint, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, e := client(Pair{}).Do(req)
	if e != nil {
		http.Error(w, "Service unavailable", 502)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		http.Error(w, fmt.Sprintf("ComfyUI returned %d", res.StatusCode), 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	io.Copy(w, io.LimitReader(res.Body, 16<<20))
}

// Only this fixed catalog can be installed remotely. Hashes are the file
// SHA-256 values published on Comfy-Org/Wan-2.1, not the Xet identifiers.
type wanFile struct{ folder, name, hash string }

var wanFiles = []wanFile{
	{"diffusion_models", "wan2.1_t2v_1.3B_fp16.safetensors", "be531024cd9018cb5b48c40cfbb6a6191645b1c792eb8bf4f8c1c6e10f924dc5"},
	{"text_encoders", "umt5_xxl_fp8_e4m3fn_scaled.safetensors", "c3355d30191f1f066b26d93fba017ae9809dce6c627dda5f6a66eaa651204f68"},
	{"vae", "wan_2.1_vae.safetensors", "2fc39d31359a4b0a64f55876d8ff7fa8d780956ae2cb13463b0223e15148976b"},
}

func (f wanFile) url() string {
	return "https://huggingface.co/Comfy-Org/Wan-2.1/resolve/main/split_files/" + f.folder + "/" + f.name
}
func missingWan() ([]wanFile, error) {
	missing := []wanFile{}
	for _, f := range wanFiles {
		dst, e := modelPath(f.url(), f.hash, f.folder)
		if e != nil {
			return nil, e
		}
		st, e := os.Lstat(dst)
		if os.IsNotExist(e) {
			missing = append(missing, f)
			continue
		}
		if e != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return nil, errors.New("Check the existing file in " + f.folder + ": " + f.name)
		}
	}
	return missing, nil
}

var wanRunning bool
var wanResult string

func wanPC(w http.ResponseWriter, start bool) {
	files, e := missingWan()
	if e != nil {
		http.Error(w, e.Error(), 409)
		return
	}
	if start && len(files) > 0 {
		if !job(func() error {
			mu.Lock()
			wanRunning = true
			wanResult = ""
			note = "Starting Wan download…"
			mu.Unlock()
			for _, f := range files {
				if err := downloadModel(f.url(), f.hash, f.folder); err != nil {
					mu.Lock()
					wanRunning = false
					wanResult = "Could not install " + f.name + ". Check PC storage and connection, then retry."
					mu.Unlock()
					return err
				}
			}
			mu.Lock()
			wanRunning = false
			wanResult = "New files verified. Refresh ComfyUI."
			mu.Unlock()
			return nil
		}) {
			http.Error(w, "Windows is busy. Try again shortly.", 409)
			return
		}
	}
	mu.Lock()
	defer mu.Unlock()
	msg := wanResult
	if wanRunning {
		msg = "Installing on Windows…"
		if strings.HasPrefix(note, "Downloading •") {
			msg = note
		}
	}
	names := []string{}
	for _, f := range files {
		names = append(names, f.folder+"/"+f.name)
	}
	if len(names) == 0 && !wanRunning {
		msg = "All three files are in place. Refresh ComfyUI."
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"missing": names, "busy": busy || stopping, "message": msg})
}

const wanRoute = "/_renderlink/wan"

func wanControl(w http.ResponseWriter, r *http.Request, p Pair) {
	start := r.URL.Path == "/wan-install"
	if host {
		wanPC(w, start)
		return
	}
	if !valid(p) {
		http.Error(w, "Pair with Windows first.", 409)
		return
	}
	method := "GET"
	if start {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(r.Context(), method, endpoint(p)+wanRoute, nil)
	if e != nil {
		http.Error(w, "Check PC address.", 400)
		return
	}
	req.Header.Set("X-RenderLink", p.Token)
	req.Header.Set("X-RenderLink-Catalog", "wan")
	res, e := client(p).Do(req)
	if e != nil {
		http.Error(w, "Windows unavailable.", 502)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 409 {
		http.Error(w, "Check pairing and update Windows RenderLink to RC5.", 502)
		return
	}
	w.WriteHeader(res.StatusCode)
	io.Copy(w, io.LimitReader(res.Body, 4096))
}
