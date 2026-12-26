package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSolo(t *testing.T) {
	dashboard(t)
	orig, old, encoder, addr := page, studioModels[kleinModel], wanFiles[1], local
	defer func() { solo = false; page, studioModels[kleinModel], wanFiles[1], local = orig, old, encoder, addr }()
	solo = true
	configureSolo()
	if !strings.Contains(page, "const solo=true") || !strings.Contains(page, "Download on Mac") {
		t.Fatal("paired UI")
	}
	if !strings.Contains(page, "--atlas:url(data:image/webp;base64,"+animeArt) || strings.Contains(page, "ATLAS_DATA") || !strings.Contains(page, "Anime Studio AI") {
		t.Fatal("missing Anime Studio AI skin or art")
	}
	var catalog map[string][]struct{ Name, Folder, URL string }
	if json.Unmarshal([]byte(soloCatalog()), &catalog) != nil || len(catalog) != 3 || len(catalog["wan"]) != 3 || len(catalog["realvis"]) != 1 || len(catalog["klein"]) != 3 {
		t.Fatal("missing workflows")
	}
	for _, files := range catalog {
		for _, f := range files {
			task, e := prepareTask(modelRequest{URL: f.URL, Category: f.Folder})
			if e != nil || len(task.hash) != 64 || filepath.Base(task.dst) != f.Name || strings.Contains(f.Name, "fp8") {
				t.Fatalf("invalid Solo model %s", f.Name)
			}
		}
	}
	if !strings.Contains(page, "const packs="+soloCatalog()) || !strings.Contains(page, "id=fresco") {
		t.Fatal("studio missing")
	}
	for _, route := range []string{"/pair", "/forget", "/install", "/wan-install", "/suggest", "/inbox"} {
		if action(route, "{}").Code != 404 {
			t.Fatal(route)
		}
	}
	for _, route := range []string{"/story", "/queue", "/transfer"} {
		if action(route, "{}").Code != 409 {
			t.Fatal(route)
		}
	}
	if installedSolo() {
		t.Fatal("new install")
	}
	if err := os.MkdirAll(path("engine-0.50.0/venv/bin"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"ready", "main.py", "venv/bin/python"} {
		if err := os.WriteFile(path(filepath.Join(soloVersion, file)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if !installedSolo() {
		t.Fatal("incomplete")
	}
	for _, m := range []modelRequest{{URL: studioModels[kleinModel].link, Category: "diffusion_models"}, {URL: wanFiles[1].url(), Category: "text_encoders"}} {
		task, err := prepareTask(m)
		if err != nil || len(task.hash) != 64 || strings.Contains(task.dst, "fp8") || !strings.HasPrefix(task.dst, path(filepath.Join("ComfyUI", "models", m.Category))) {
			t.Fatal(err, task)
		}
	}
	for _, device := range []string{"mps", "cpu", "cuda"} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/system_stats" || r.Header.Get("X-RenderLink") != "" {
				t.Error("unexpected request")
			}
			io.WriteString(w, `{"devices":[{"type":"`+device+`","name":"Apple","vram_total":68719476736}]}`)
		}))
		local = server.URL
		if endpoint(peer) != local {
			t.Fatal("external endpoint")
		}
		_, ok := status(peer)
		server.Close()
		if ok != (device == "mps") {
			t.Fatal(device, ok)
		}
	}
	rec := httptest.NewRecorder()
	storyControl(rec, nil, Pair{}, storyRequest{Action: "video", photoOptions: photoOptions{Quality: "ultra"}})
	if rec.Code != 400 {
		t.Fatal("unsafe preset")
	}
}

func TestAnimeFrameRate(t *testing.T) {
	old := solo
	solo = true
	defer func() { solo = old }()
	for _, fps := range []int{8, 12, 16, 24} {
		g := storyGraph("rain", "start.png", 2, false, 1, photoOptions{Quality: "compact", FPS: fps})
		if g["8"]["inputs"].(inputs)["length"] != fps*2+1 || g["32"]["inputs"].(inputs)["fps"] != fps {
			t.Fatalf("invalid %d fps shot", fps)
		}
	}
}
