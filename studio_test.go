package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func dashboard(t *testing.T) {
	dir = t.TempDir()
	host = false
	peer = Pair{"192.168.2.8", random(), random(), ""}
	ui = "127.0.0.1:18444"
	secret = random()
	note = ""
	unavailable = false
	stopping = false
	if e := save(peer); e != nil {
		t.Fatal(e)
	}
}
func action(route, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "http://"+ui+route, strings.NewReader(body))
	r.Header.Set("X-Control", secret)
	control(w, r)
	return w
}
func TestPairChanges(t *testing.T) {
	dashboard(t)
	old := peer
	for _, b := range []string{`{"Pair":{"Token":"bad"}}`, `{}`, `{"IP":"8.8.8.8"}`, "{"} {
		if action("/pair", b).Code != 400 || peer != old {
			t.Fatal("invalid change", b)
		}
	}
	if action("/pair", `{"IP":"192.168.2.17"}`).Code != 200 || peer.IP != "192.168.2.17" {
		t.Fatal("change")
	}
	if action("/forget", "{}").Code != 200 || valid(peer) {
		t.Fatal("forget")
	}
	b, _ := json.Marshal(map[string]Pair{"Pair": old})
	if action("/pair", string(b)).Code != 200 || peer != old {
		t.Fatal("import")
	}
	host = true
	setup()
	old = peer
	good := dir
	dir = filepath.Join(dir, "missing")
	if action("/forget", "{}").Code != 500 || peer != old || !strings.Contains(note, "failed") {
		t.Fatal("false revocation")
	}
	dir = good
	setup()
	if peer != old {
		t.Fatal("unexpected pairing")
	}
	if action("/pair", `{"IP":"192.168.2.1"}`).Code != 200 {
		t.Fatal("export")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	c, e := net.Dial("tcp", l.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	s, e := tracker{l}.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if action("/forget", "{}").Code != 200 || peer.Token == old.Token {
		t.Fatal("revoke")
	}
	c.SetReadDeadline(time.Now().Add(time.Second))
	if _, e = c.Read(make([]byte, 1)); e != io.EOF {
		t.Fatal("connection retained", e)
	}
	setup()
	if peer.Token == old.Token {
		t.Fatal("revocation lost")
	}
}
func TestStudio(t *testing.T) {
	dashboard(t)
	host = true
	old := local
	defer func() { local = old }()
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/queue":
			if r.Method == "POST" {
				b, _ := io.ReadAll(r.Body)
				if string(b) != `{"delete":["test"]}` {
					t.Error("delete")
				}
			}
			io.WriteString(w, `{"queue_running":[],"queue_pending":[[1,"test"]]}`)
		case "/models/vae":
			io.WriteString(w, `["file"]`)
		case "/history":
			io.WriteString(w, "{}")
		case "/interrupt":
			if r.Method != "POST" {
				t.Error("method")
			}
		default:
			mock(w, r)
		}
	}))
	local = svc.URL
	if idle() == nil {
		t.Fatal("unsafe quit")
	}
	for _, path := range []string{"/state", "/queue", "/models", "/history", "/system_stats", "/remove", "/interrupt"} {
		w := action(path, `{"Category":"vae","IP":"test"}`)
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
		if path == "/state" && !strings.Contains(w.Body.String(), `"ok":true`) {
			t.Fatal("state")
		}
	}
	if action("/models", `{"Category":"../"}`).Code != 400 {
		t.Fatal("category")
	}
	svc.Close()
	if idle() == nil {
		t.Fatal("offline")
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"queue_running":[],"queue_pending":[]}`)
	}))
	defer empty.Close()
	local = empty.URL
	if e := idle(); e != nil {
		t.Fatal(e)
	}
}
func TestModels(t *testing.T) {
	dashboard(t)
	host = true
	folder := t.TempDir()
	for _, n := range []string{"python_embeded/python.exe", "ComfyUI/main.py"} {
		p := filepath.Join(folder, n)
		os.MkdirAll(filepath.Dir(p), 0700)
		os.WriteFile(p, nil, 0600)
	}
	os.WriteFile(path("folder"), []byte(folder), 0600)
	link := "https://huggingface.co/org/repo/resolve/main/test.safetensors"
	if p, e := modelPath(link, random(), "vae"); e != nil || p != filepath.Join(folder, "ComfyUI", "models", "vae", "test.safetensors") {
		t.Fatal(p, e)
	}
	for _, v := range []string{link + ".exe", strings.Replace(link, "https", "http", 1), strings.Replace(link, "huggingface.co", "example.com", 1)} {
		if _, e := modelPath(v, random(), "vae"); e == nil {
			t.Fatal("accepted", v)
		}
	}
}
func TestAddressRecovery(t *testing.T) {
	dashboard(t)
	p := peer
	yes := func(n Pair) (string, bool) { return "", n.Token == p.Token && n.Pin == p.Pin }
	if adoptAddress(p, "8.8.8.8", yes) || adoptAddress(p, "192.168.1.1", func(Pair) (string, bool) { return "", false }) {
		t.Fatal("unverified")
	}
	if !adoptAddress(p, "192.168.1.4", yes) || adoptAddress(p, "192.168.1.5", yes) {
		t.Fatal("stale address")
	}
	setup()
	if peer.IP != "192.168.1.4" {
		t.Fatal("not persisted")
	}
}
func TestResume(t *testing.T) {
	data := "abcdef"
	file := filepath.Join(t.TempDir(), "test.partial")
	os.WriteFile(file, []byte("abc"), 0600)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=3-" {
			t.Error("missing range")
		}
		w.Header().Set("Content-Range", "bytes 3-5/6")
		w.WriteHeader(206)
		io.WriteString(w, "def")
	}))
	defer s.Close()
	if e := archiveDownload(s.Client(), s.URL, file, "sha256:"+digest([]byte(data)), 6); e != nil {
		t.Fatal(e)
	}
	if e := archiveDownload(s.Client(), s.URL, file, "bad", 6); e == nil {
		t.Fatal("accepted mismatch")
	}
	if _, e := os.Stat(file); !os.IsNotExist(e) {
		t.Fatal("stale bytes")
	}
}

func TestWanCatalog(t *testing.T) {
	dashboard(t)
	host = true
	defer func() { host = false }()
	folder := t.TempDir()
	for _, n := range []string{"python_embeded/python.exe", "ComfyUI/main.py"} {
		p := filepath.Join(folder, n)
		os.MkdirAll(filepath.Dir(p), 0700)
		os.WriteFile(p, nil, 0600)
	}
	os.WriteFile(path("folder"), []byte(folder), 0600)
	for i, f := range wanFiles {
		list, e := missingWan()
		if e != nil || len(list) != 3-i {
			t.Fatal(list, e)
		}
		dst, e := modelPath(f.url(), f.hash, "checkpoints")
		if e != nil || dst != filepath.Join(folder, "ComfyUI", "models", []string{"diffusion_models", "text_encoders", "vae"}[i], f.name) {
			t.Fatal(dst, e)
		}
		os.MkdirAll(filepath.Dir(dst), 0700)
		os.WriteFile(dst, []byte("existing"), 0600)
	}
	if w := action("/wan-install", "{}"); w.Code != 200 || !strings.Contains(w.Body.String(), `"missing":[]`) {
		t.Fatal(w.Body.String())
	}
	for i := 0; i < 3; i++ {
		r := httptest.NewRequest("POST", "https://pc"+wanRoute, nil)
		r.RemoteAddr = "192.168.1.55:1234"
		if i > 0 {
			r.Header.Set("X-RenderLink", peer.Token)
		}
		if i > 1 {
			r.Header.Set("X-RenderLink-Catalog", "wan")
		}
		w := httptest.NewRecorder()
		servePC(w, r)
		if w.Code != []int{403, 403, 200}[i] {
			t.Fatal(i, w.Code)
		}
	}
}
