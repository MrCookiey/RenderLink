package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDesktopBoundary(t *testing.T) {
	dashboard(t)
	for _, key := range []string{"", random(), secret} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://"+ui+"/", nil)
		r.Header.Set("X-Control", key)
		control(w, r)
		if strings.Contains(w.Body.String(), secret) != (key == secret) || strings.Contains(w.Body.String(), "id=storyNav") != (key == secret) {
			t.Fatal("unexpected window access")
		}
	}
	links := `["https://huggingface.co/test/repo/resolve/main/a.safetensors"]`
	for _, origin := range []string{"https://example.org", "http://" + ui} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://"+ui+"/suggest", strings.NewReader(links))
		r.Header.Set("Origin", origin)
		r.Header.Set("X-RenderLink-Review", "1")
		control(w, r)
		if (w.Code == 202) != (origin == "http://"+ui) {
			t.Fatal(w.Code)
		}
	}
	if strings.TrimSpace(action("/inbox", "{}").Body.String()) != links || action("/inbox", "{}").Body.String() != "[]" {
		t.Fatal("bad suggestion handoff")
	}
}
