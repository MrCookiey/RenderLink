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

var categories = map[string]bool{"checkpoints": true, "diffusion_models": true, "vae": true, "loras": true, "text_encoders": true}
var filename = regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9_.-]*[.]safetensors$")

func modelPath(raw, hash, cat string) (string, error) {
	u, e := url.Parse(raw)
	b, err := hex.DecodeString(hash)
	if e != nil || u.Scheme != "https" || u.Host != "huggingface.co" || u.User != nil || !strings.Contains(u.Path, "/resolve/") || !filename.MatchString(filepath.Base(u.Path)) || err != nil || len(b) != 32 || !categories[cat] {
		return "", errors.New("Use a Hugging Face resolve link to a .safetensors file and its SHA-256 hash.")
	}
	if !exists(root()) {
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
	if unavailable || (!host && !valid(current())) {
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
