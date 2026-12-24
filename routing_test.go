package main

import (
	"net/http/httptest"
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
