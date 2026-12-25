package main

import (
	"encoding/hex"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRouting(t *testing.T) {
	dashboard(t)
	for _, u := range []string{"https://example.org/a/b/resolve/main/x.safetensors", "https://huggingface.co/a/b/resolve/main/../x.safetensors", "https://huggingface.co/a/b/resolve/main/x.exe", "https://user@huggingface.co/a/b/resolve/main/x.safetensors", "https://huggingface.co/a/b/resolve/main/x.safetensors?secret=1", wanFiles[2].url()} {
		if _, err := prepareTask(modelRequest{u, "loras"}); err == nil || strings.Contains(err.Error(), "portable") {
			t.Fatal(u, err)
		}
	}
	r := httptest.NewRequest("POST", "https://pc"+transferPath, nil)
	r.RemoteAddr = "192.168.1.1:3030"
	r.Header.Set("X-RenderLink", peer.Token)
	w := httptest.NewRecorder()
	servePC(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestWan22Routing(t *testing.T) {
	dashboard(t)
	host = true
	defer func() { host = false }()
	for _, n := range []string{"python_embeded/python.exe", "ComfyUI/main.py"} {
		p := filepath.Join(dir, n)
		os.MkdirAll(filepath.Dir(p), 0700)
		os.WriteFile(p, nil, 0600)
	}
	os.WriteFile(path("folder"), []byte(dir), 0600)
	for _, m := range studioModels {
		tsk, e := prepareTask(modelRequest{m.link, m.folder})
		if e != nil || tsk.hash != m.hash || len(tsk.hash) != 64 || filepath.Base(tsk.dst) != m.name {
			t.Fatal(m.name, e)
		}
	}
	task, err := prepareTask(modelRequest{photoURL, "checkpoints"})
	if err != nil || task.hash != photoModel.hash || filepath.Base(task.dst) != photoModel.name {
		t.Fatal("photo checkpoint", err)
	}
	if _, err := prepareTask(modelRequest{photoURL, "vae"}); err == nil {
		t.Fatal("wrong photo folder")
	}
	if len(wan22Files) != 4 {
		t.Fatal("expected four Wan 2.2 files")
	}
	for _, f := range wan22Files {
		for _, base := range []string{wan22Alias, wan22Base} {
			suffix := f.folder + "/" + f.name
			task, err := prepareTask(modelRequest{base + suffix, f.folder})
			if err != nil || task.URL != wan22Base+suffix || task.dst != filepath.Join(dir, "ComfyUI", "models", f.folder, f.name) {
				t.Fatal(task, err)
			}
			if b, e := hex.DecodeString(task.hash); e != nil || len(b) != 32 {
				t.Fatal("missing digest", task)
			}
			if _, e := prepareTask(modelRequest{base + suffix, "vae"}); e == nil {
				t.Fatal("wrong folder")
			}
		}
	}
}
