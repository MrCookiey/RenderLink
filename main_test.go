package main

import (
	"bufio"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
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

func mock(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-RenderLink") != "" {
		http.Error(w, "credential leak", 500)
		return
	}
	if name, ok := strings.CutPrefix(r.URL.Path, "/object_info/"); ok {
		json.NewEncoder(w).Encode(inputs{name: inputs{}})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/history/story-") {
		id := strings.TrimPrefix(r.URL.Path, "/history/")
		if strings.HasSuffix(id, ".mp4") {
			time.Sleep(3300 * time.Millisecond)
		}
		json.NewEncoder(w).Encode(inputs{id: inputs{"outputs": inputs{"31": inputs{"images": []inputs{{"filename": id, "type": "output", "subfolder": "RenderLink/Story"}}}}}})
		return
	}
	switch r.URL.Path {
	case "/models/frame_interpolation", "/models/upscale_models", "/models/vae", "/models/diffusion_models", "/models/text_encoders", "/models/loras":
		names := []string{}
		for _, m := range studioModels {
			if r.URL.Path == "/models/"+m.folder {
				names = append(names, m.name)
			}
		}
		for _, m := range append(append([]wanFile{}, wanFiles...), wan22Files...) {
			if "/models/"+m.folder == r.URL.Path {
				names = append(names, m.name)
			}
		}
		json.NewEncoder(w).Encode(names)
	case "/upload/image":
		f, h, e := r.FormFile("image")
		if e != nil {
			http.Error(w, "upload", 400)
			return
		}
		f.Close()
		json.NewEncoder(w).Encode(inputs{"name": h.Filename, "type": "input"})
	case "/prompt":
		data, _ := io.ReadAll(r.Body)
		if strings.Contains(string(data), "RenderLink/Story/") {
			ext := ".png"
			if strings.Contains(string(data), "SaveVideo") {
				ext = ".mp4"
			}
			var submission struct {
				Client string `json:"client_id"`
			}
			json.Unmarshal(data, &submission)
			if len(submission.Client) < 10 {
				http.Error(w, "no client", 400)
				return
			}
			json.NewEncoder(w).Encode(inputs{"prompt_id": "story-" + submission.Client[:10] + ext})
			return
		}
		if strings.Contains(string(data), "fixture scene") {
			io.WriteString(w, `{"prompt_id":"mock-id"}`)
		} else {
			w.Write(data)
		}
	case "/history/mock-id":
		io.WriteString(w, `{"mock-id":{"outputs":{"11":{"images":[{"filename":"fixture.mp4","type":"output"}]}}}}`)
	case "/view":
		if strings.HasSuffix(r.URL.Query().Get("filename"), ".png") {
			http.ServeFile(w, r, "fixture.png")
			return
		}
		http.ServeFile(w, r, "fixture.mp4")
	case "/queue":
		io.WriteString(w, `{"queue_running":[],"queue_pending":[[1,"example"]]}`)
	case "/history":
		io.WriteString(w, `{}`)
	case "/models/checkpoints":
		io.WriteString(w, `["sample.safetensors","RealVisXL_V5.0_fp16.safetensors"]`)
	case "/system_stats":
		io.WriteString(w, `{"devices":[{"name":"cuda:0 NVIDIA mock","vram_total":12884901888,"vram_free":8589934592}]}`)
	case "/ws":
		key := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		c, b, _ := w.(http.Hijacker).Hijack()
		defer c.Close()
		fmt.Fprintf(b, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(key[:]))
		if sid := r.URL.Query().Get("clientId"); len(sid) >= 10 {
			b.Flush()
			for _, step := range []int{1, 6} {
				msg := fmt.Sprintf(`{"type":"progress","data":{"prompt_id":"story-%s.mp4","node":"13","value":%d,"max":10}}`, sid[:10], step)
				b.Write([]byte{129, byte(len(msg))})
				b.WriteString(msg)
				b.Flush()
				time.Sleep(1200 * time.Millisecond)
			}
			return
		}
		b.Write([]byte{129, 2, 79, 75})
		b.Flush()
		time.Sleep(time.Millisecond * 100)
	default:
		io.Copy(w, r.Body)
	}
}
func TestLink(t *testing.T) {
	dir = t.TempDir()
	host = true
	cert := setup()
	p := peer
	if !valid(Pair{"192.168.2.25", p.Pin, p.Token, ""}) || valid(Pair{"8.8.8.8", p.Pin, p.Token, ""}) {
		t.Fatal("address")
	}
	setup()
	if peer != p {
		t.Fatal("pair did not persist")
	}
	svc := httptest.NewServer(http.HandlerFunc(mock))
	defer svc.Close()
	local = svc.URL
	server := httptest.NewUnstartedServer(http.HandlerFunc(servePC))
	defer server.Close()
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	host = false
	p.IP = "127.0.0.1"
	c := http.Client{Transport: transport(p)}
	r, e := c.Get(server.URL)
	if e != nil || r.StatusCode != 403 {
		t.Fatal("unauthorized", e)
	}
	r.Body.Close()
	wrong := p
	wrong.Pin = random()
	c.Transport = transport(wrong)
	if _, e = c.Get(server.URL); e == nil {
		t.Fatal("pin")
	}
	mac := httptest.NewServer(proxy(server.URL, p))
	defer mac.Close()
	r, e = http.Post(mac.URL+"/prompt", "application/json", strings.NewReader("test"))
	if e != nil {
		t.Fatal(e)
	}
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if string(b) != "test" {
		t.Fatal(string(b))
	}
	conn, e := net.DialTimeout("tcp", mac.Listener.Addr().String(), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(conn, "GET /ws HTTP/1.1\r\nHost: localhost\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n")
	rd := bufio.NewReader(conn)
	r, e = http.ReadResponse(rd, nil)
	if e != nil || r.StatusCode != 101 {
		t.Fatal(e)
	}
	data := make([]byte, 4)
	_, e = io.ReadFull(rd, data)
	if e != nil || string(data[2:]) != "OK" {
		t.Fatal(e)
	}
	req := httptest.NewRequest("GET", "http://127.0.0.1:8188/", nil)
	req.Header.Set("Origin", "https://example.com")
	if allowed(req, gateway) {
		t.Fatal("cross-origin")
	}
}

type fixtureTransport struct{ http.RoundTripper }

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host == "huggingface.co" {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("fixture")), ContentLength: 7, Header: http.Header{"X-Linked-Etag": []string{digest([]byte("fixture"))}}}, nil
	}
	return f.RoundTripper.RoundTrip(r)
}
func TestDemo(t *testing.T) {
	if os.Getenv("DEMO") == "" {
		t.Skip()
	}
	dir = t.TempDir()
	host = true
	for _, n := range []string{"python_embeded/python.exe", "ComfyUI/main.py"} {
		p := filepath.Join(dir, n)
		os.MkdirAll(filepath.Dir(p), 0700)
		os.WriteFile(p, nil, 0600)
	}
	os.WriteFile(path("folder"), []byte(dir), 0600)
	for i := range wanFiles {
		wanFiles[i].hash = digest([]byte("fixture"))
	}
	http.DefaultTransport = fixtureTransport{http.DefaultTransport}
	secret = random()
	ui = "127.0.0.1:18444"
	cert := setup()
	ln, e := tls.Listen("tcp4", "127.0.0.1:18443", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if e != nil {
		t.Fatal(e)
	}
	go http.Serve(tracker{ln}, http.HandlerFunc(servePC))
	go http.ListenAndServe("127.0.0.1:8188", http.HandlerFunc(mock))
	os.WriteFile("demo.url", []byte("http://"+ui+"/#"+secret), 0600)
	http.ListenAndServe(ui, http.HandlerFunc(control))
}
