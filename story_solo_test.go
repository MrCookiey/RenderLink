package main

import (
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
