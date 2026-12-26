package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Linked only by solo.sh. The paired desktop cannot switch editions via HTTP.
var edition string
var solo bool

const soloVersion = "engine-0.50.0"

//go:embed anime.html
var animeStudio string

//go:embed anime.b64
var animeArt string

//go:embed solo.html
var soloStudio string

// Use the same filenames and sources as the graphs and verified installer.
func soloCatalog() string {
	type file struct{ Name, Folder, URL string }
	packs := map[string][]file{}
	for _, key := range []string{"klein", "realvis", "wan"} {
		req := storyRequest{Action: "generate", photoOptions: photoOptions{Engine: key}}
		if key == "wan" {
			req.Action = "video"
			req.Quality = "compact"
		}
		for _, m := range modelsFor(req) {
			packs[key] = append(packs[key], file{m.name, m.folder, modelSource(m)})
		}
	}
	data, _ := json.Marshal(packs)
	return string(data)
}

func configureSolo() {
	studioModels[kleinModel].name = "flux-2-klein-4b.safetensors"
	studioModels[kleinModel].hash = "ec3d4e733a771f61c052fb4856c48b336c55eaf2c65487c2a1faeb9bbda7a343"
	studioModels[kleinModel].link = "https://huggingface.co/black-forest-labs/FLUX.2-klein-4B/resolve/main/" + studioModels[kleinModel].name
	wanFiles[1].name = "umt5_xxl_fp16.safetensors"
	wanFiles[1].hash = "7b8850f1961e1cf8a77cca4c964a358d303f490833c6c087d0cff4b2f99db2af"
	page = strings.NewReplacer("/*solo*/false", "true", "RenderLink</b>", "Anime Studio AI</b>", "RenderLink • Studio", "Anime Studio AI", "RENDERLINK SOLO", "ANIME STUDIO AI", "Quit RenderLink", "Quit Anime Studio AI", "Reopen RenderLink", "Reopen Anime Studio AI", "RenderLink stopped", "Anime Studio AI stopped", "RC12", "Solo 3", "Connection</button>", "Local engine</button>", "Connect your devices and start ComfyUI", "Start the local engine", "Open connection", "Open setup", "WINDOWS · FLUX.2 / REALVISXL + WAN 2.2　 /　 MAC · HD EXPORT", "APPLE SILICON · FLUX.2 / REALVISXL + WAN 2.2", "on your PC", "on this Mac", "Send models to Windows", "Local models", "Use the RenderLink Bridge extension or paste", "Paste", "Windows folder", "Mac folder", "Download on Windows", "Download on Mac", "Sent to Windows", "Downloading locally", "Windows busy", "Mac busy", "GPU activity", "Unified memory", "GPU load", "", "VRAM used", "Memory used").Replace(page)
	page = strings.Replace(page, "s.ok?'overview':'connect'", "s.ok?'story':'connect'", 1)
	page = strings.Replace(page, "</style><nav>", "</style>"+strings.Split(soloStudio, "<!--logic-->")[0]+"<nav>", 1)
	script := strings.Replace(strings.Split(soloStudio, "<!--logic-->")[1], "/*catalog*/null", soloCatalog(), 1)
	parts := strings.SplitN(animeStudio, "<!--logic-->", 2)
	page = strings.Replace(page, "<nav>", strings.Replace(parts[0], "ATLAS_DATA", animeArt, 1)+"<nav>", 1)
	script += "\n" + parts[1]
	page = strings.Replace(page, "refresh();setInterval", script+"\nrefresh();setInterval", 1)
}
func installedSolo() bool {
	for _, name := range []string{"ready", "main.py", "venv/bin/python"} {
		if _, e := os.Stat(path(filepath.Join(soloVersion, name))); e != nil {
			return false
		}
	}
	return true
}
func soloRunning() bool { mu.Lock(); defer mu.Unlock(); return child != nil }
func launchSolo() error {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return errors.New("Solo requires Apple silicon. Turn off Open using Rosetta on an Apple silicon Mac.")
	}
	if soloRunning() {
		return nil
	}
	check := func() error {
		l, e := net.Listen("tcp4", gateway)
		if e != nil {
			return errors.New("Port 8188 is busy. Quit paired RenderLink or other ComfyUI sessions and try again.")
		}
		return l.Close()
	}
	if e := check(); e != nil {
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	bin := filepath.Dir(exe)
	rootDir := path(soloVersion)
	data := path("ComfyUI")
	for _, folder := range []string{rootDir, data, filepath.Join(data, "models")} {
		if e = os.MkdirAll(folder, 0700); e != nil {
			return e
		}
	}
	log, e := os.OpenFile(path("engine.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer log.Close()
	command := func(name string, args ...string) *exec.Cmd {
		c := exec.Command(name, args...)
		c.Dir = rootDir
		c.Stdout = log
		c.Stderr = log
		c.Env = append(os.Environ(), "UV_PYTHON_INSTALL_DIR="+path("python"), "UV_CACHE_DIR="+path("cache"), "PYTORCH_ENABLE_MPS_FALLBACK=1", "PYTHONNOUSERSITE=1", "PYTHONPATH=")
		return c
	}
	py := filepath.Join(rootDir, "venv/bin/python")
	if !installedSolo() {
		uv := filepath.Join(bin, "uv")
		for _, step := range []struct {
			title string
			cmd   *exec.Cmd
		}{
			{"Unpacking ComfyUI", command("/usr/bin/ditto", "-x", "-k", filepath.Join(bin, "../Resources/ComfyUI.zip"), rootDir)},
			{"Installing private Python 3.12", command(uv, "--no-config", "venv", "--allow-existing", "--python", "3.12", "--managed-python", "venv")},
			{"Installing PyTorch and ComfyUI dependencies", command(uv, "--no-config", "pip", "install", "--python", py, "-r", "requirements.txt")},
			{"Checking Apple Metal", command(py, "-c", "import torch; assert torch.backends.mps.is_available(), 'MPS unavailable'")},
		} {
			message(step.title + "…")
			if e = step.cmd.Run(); e != nil {
				return fmt.Errorf("%s failed (%v). See %s", step.title, e, log.Name())
			}
		}
		if e = os.WriteFile(filepath.Join(rootDir, "ready"), []byte("ok"), 0600); e != nil {
			return e
		}
	}
	if e = check(); e != nil {
		return e
	}
	c := command(py, "-u", "main.py", "--base-directory", data, "--listen", "127.0.0.1", "--port", "8188", "--disable-auto-launch", "--disable-all-custom-nodes", "--offline")
	c.Env = append(c.Env, "HF_HUB_OFFLINE=1", "TRANSFORMERS_OFFLINE=1")
	if e = c.Start(); e != nil {
		return e
	}
	mu.Lock()
	child = c
	note = ""
	mu.Unlock()
	go func() {
		_ = c.Wait()
		mu.Lock()
		defer mu.Unlock()
		if child == c {
			child = nil
			if !stopping {
				note = "Local engine stopped. See " + path("engine.log")
			}
		}
	}()
	return nil
}
