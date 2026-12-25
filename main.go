package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html
var page string
var host = runtime.GOOS == "windows"
var dir, ui, secret, note string
var mu sync.Mutex
var busy, unavailable bool
var child *exec.Cmd
var peer Pair
var local = "http://127.0.0.1:8188"
var gateway = "127.0.0.1:8188"

type Pair struct{ IP, Pin, Token, Name string }

func path(s string) string   { return filepath.Join(dir, s) }
func random() string         { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func valid(p Pair) bool {
	ip := net.ParseIP(p.IP)
	if ip.To4() == nil || !ip.IsPrivate() {
		return false
	}
	for _, s := range []string{p.Pin, p.Token} {
		if _, e := hex.DecodeString(s); e != nil || len(s) != 64 {
			return false
		}
	}
	return true
}
func ips() []string {
	if solo {
		return nil
	}
	var a []string
	aa, _ := net.InterfaceAddrs()
	for _, v := range aa {
		i, _, _ := net.ParseCIDR(v.String())
		if i.To4() != nil && i.IsPrivate() {
			a = append(a, i.String())
		}
	}
	return a
}
func setup() tls.Certificate {
	b, e := os.ReadFile(path("pair.json"))
	if e == nil {
		json.Unmarshal(b, &peer)
	}
	if !host {
		if !valid(peer) {
			peer = Pair{}
		}
		return tls.Certificate{}
	}
	seed, e := os.ReadFile(path("key"))
	if e != nil || len(seed) != 32 {
		seed = make([]byte, 32)
		rand.Read(seed)
		must(os.WriteFile(path("key"), seed, 0600))
	}
	k := ed25519.NewKeyFromSeed(seed)
	t := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(5, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}
	der, e := x509.CreateCertificate(rand.Reader, t, t, k.Public(), k)
	must(e)
	peer.Pin = digest(k.Public().(ed25519.PublicKey))
	if len(peer.Token) != 64 {
		peer.Token = random()
	}
	must(save(peer))
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}
}
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func current() Pair { mu.Lock(); defer mu.Unlock(); return peer }
func transport(p Pair) *http.Transport {
	return &http.Transport{IdleConnTimeout: 45 * time.Second, MaxIdleConnsPerHost: 8, DialContext: (&net.Dialer{Timeout: 4 * time.Second}).DialContext, TLSHandshakeTimeout: 5 * time.Second, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, // Require the exact public key from the pairing file instead of a public CA.
		VerifyConnection: func(c tls.ConnectionState) error {
			if len(c.PeerCertificates) > 0 {
				if k, ok := c.PeerCertificates[0].PublicKey.(ed25519.PublicKey); ok && digest(k) == p.Pin {
					return nil
				}
			}
			return errors.New("PC key changed. Check the address or import a fresh pairing file.")
		}}}
}
func endpoint(p Pair) string {
	if solo {
		return local
	}
	return "https://" + p.IP + ":18443"
}
func proxy(to string, p Pair) *httputil.ReverseProxy {
	u, _ := url.Parse(to)
	rp := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(u)
		r.Out.Header.Del("X-RenderLink")
		r.Out.Header.Del("X-RenderLink-Catalog")
		if p.Token != "" {
			r.Out.Header.Set("X-RenderLink", p.Token)
		}
	}}
	if p.Token != "" {
		rp.Transport = pooled(p)
	}
	return rp
}
func allowed(r *http.Request, address string) bool {
	if r.Host != address && r.Host != strings.Replace(address, "127.0.0.1", "localhost", 1) {
		return false
	}
	origin := r.Header.Get("Origin")
	return (origin == "" || origin == "http://"+r.Host) && r.Header.Get("Sec-Fetch-Site") != "cross-site"
}
func servePC(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if remote := net.ParseIP(ip); !remote.IsPrivate() && !remote.IsLoopback() {
		http.Error(w, "Home network only", 403)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-RenderLink")), []byte(current().Token)) != 1 {
		http.Error(w, "Pair again", 403)
		return
	}
	if r.Header.Get("Origin") != "" {
		r.Header.Set("Origin", local)
	}
	if r.URL.Path == transferPath {
		if r.Method != "POST" || r.Header.Get("X-RenderLink-Catalog") != "models" {
			http.Error(w, "Use RenderLink Models", 403)
			return
		}
		var items []modelRequest
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&items) != nil {
			http.Error(w, "Invalid list", 400)
			return
		}
		transferPC(w, items)
		return
	}
	if r.URL.Path == wanRoute {
		if r.Header.Get("X-RenderLink-Catalog") != "wan" || (r.Method != "GET" && r.Method != "POST") {
			http.Error(w, "Use Models in RenderLink", 403)
			return
		}
		wanPC(w, r.Method == "POST")
		return
	}
	if r.URL.Path == "/_renderlink/gpu" {
		gpu(w)
		return
	}
	proxy(local, Pair{}).ServeHTTP(w, r)
}
func serveMac(w http.ResponseWriter, r *http.Request) {
	p := current()
	if !allowed(r, gateway) || !valid(p) {
		http.Error(w, "Open RenderLink to pair", 403)
		return
	}
	if r.URL.Path == "/_renderlink/identity" {
		io.WriteString(w, `{"bridge":"RenderLink 2"}`)
		return
	}
	proxy(endpoint(p), p).ServeHTTP(w, r)
}
func client(p Pair) *http.Client {
	c := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if p.Token != "" {
		c.Transport = pooled(p)
	}
	return c
}
func status(p Pair) (string, bool) {
	addr := local
	c := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if !host && !solo {
		if !valid(p) {
			return "Waiting for a pairing file", false
		}
		addr = endpoint(p)
		c.Transport = pooled(p)
	}
	req, _ := http.NewRequest("GET", addr+"/system_stats", nil)
	if !host && !solo {
		req.Header.Set("X-RenderLink", p.Token)
	}
	res, e := c.Do(req)
	if e != nil {
		return e.Error(), false
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return res.Status + " • Check the pairing file and ComfyUI", false
	}
	var v struct {
		Devices []struct {
			Type       string
			Name       string
			Vram_total int64
		}
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&v) != nil {
		return "Unexpected service on port 8188", false
	}
	for _, d := range v.Devices {
		if solo {
			if strings.EqualFold(d.Type, "mps") || strings.Contains(strings.ToLower(d.Name), "mps") {
				return fmt.Sprintf("Apple Metal · %.1f GiB unified memory", float64(d.Vram_total)/(1<<30)), true
			}
			continue
		}
		if strings.Contains(strings.ToLower(d.Name), "cuda") {
			return fmt.Sprintf("%s  ·  %.1f GiB", d.Name, float64(d.Vram_total)/(1<<30)), true
		}
	}
	if solo {
		return "Metal unavailable. Check macOS and PyTorch.", false
	}
	return "ComfyUI responded without a CUDA device", false
}
func message(s string) { mu.Lock(); note = s; mu.Unlock() }
func job(fn func() error) bool {
	mu.Lock()
	defer mu.Unlock()
	if busy || stopping {
		return false
	}
	busy = true
	go func() {
		e := fn()
		mu.Lock()
		defer mu.Unlock()
		if e != nil {
			note = e.Error()
		}
		busy = false
	}()
	return true
}
func control(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !allowed(r, ui) {
		http.Error(w, "Local access only", 403)
		return
	}
	if solo {
		switch r.URL.Path {
		case "/", "/state", "/quit", "/solo-start":
		case "/queue", "/system_stats", "/history", "/models", "/gpu", "/remove", "/interrupt", "/story", "/transfer":
			if !soloRunning() {
				http.Error(w, "Start the local engine first.", 409)
				return
			}
		default:
			http.NotFound(w, r)
			return
		}
	}
	if r.Method == "GET" && r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if secret != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Control")), []byte(secret)) == 1 {
			io.WriteString(w, strings.Replace(page, "/*desktop-key*/''", "'"+secret+"'", 1))
		} else {
			if solo {
				http.NotFound(w, r)
				return
			}
			io.WriteString(w, linkReceiver)
		}
		return
	}
	if r.Method == "POST" && r.URL.Path == "/suggest" {
		suggest(w, r)
		return
	}
	if r.Method != "POST" || secret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Control")), []byte(secret)) != 1 {
		http.Error(w, "Reopen RenderLink", 403)
		return
	}
	var a struct {
		Story               storyRequest
		Items               []modelRequest
		Pair                *Pair
		Leave               bool
		URL, Hash, Category string
		IP, Folder          string
	}
	limit := int64(8192)
	if r.URL.Path == "/story" {
		limit = 36 << 20
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(&a) != nil {
		http.Error(w, "Invalid request", 400)
		return
	}
	p := current()
	switch r.URL.Path {
	case "/queue", "/system_stats", "/history", "/models", "/gpu", "/remove", "/interrupt":
		studio(w, r, a.Category, a.IP)
	case "/story":
		storyControl(w, r, p, a.Story)
	case "/transfer":
		transferControl(w, r, p, a.Items)
	case "/wan-status", "/wan-install":
		wanControl(w, r, p)
	case "/model":
		if !host {
			http.Error(w, "Use the PC", 403)
			return
		}
		job(func() error { return downloadModel(a.URL, a.Hash, a.Category) })
	case "/inbox":
		select {
		case links := <-reviewInbox:
			json.NewEncoder(w).Encode(links)
		default:
			io.WriteString(w, "[]")
		}
	case "/solo-start":
		if !solo {
			http.NotFound(w, r)
			return
		}
		if !job(launchSolo) {
			http.Error(w, "Already busy", 409)
		}
	case "/state":
		mu.Lock()
		n, b := note, busy
		mu.Unlock()
		s, ok := "Connection unavailable", false
		if solo && !soloRunning() {
			s = "Set up the engine on this Mac."
		} else if !unavailable {
			s, ok = status(p)
			if solo && !ok && strings.HasPrefix(s, "Get ") {
				s = "Starting local engine…"
			}
			if !solo && !host && !ok && valid(p) {
				reconnect(p)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"installed": solo && installedSolo(), "running": solo && soloRunning(), "host": host, "ips": ips(), "ip": p.IP, "busy": b, "note": n, "device": s, "ok": ok, "paired": valid(p), "folder": root()})
	case "/pair":
		if host {
			p.IP = a.IP
			p.Name, _ = os.Hostname()
			if !valid(p) {
				http.Error(w, "Select a private IPv4 address", 400)
				return
			}
			json.NewEncoder(w).Encode(p)
			return
		}
		change(w, a.Pair, a.IP, false)
	case "/forget":
		change(w, nil, "", true)
	case "/start":
		if host {
			job(func() error { return start(a.Folder) })
		}
	case "/install":
		if host {
			job(install)
		}
	case "/quit":
		storyLock.Lock()
		working := storyRunning
		storyLock.Unlock()
		if working {
			http.Error(w, "Wait for the storyboard job to finish.", 409)
			return
		}
		quit(w, a.Leave && !solo)
	default:
		http.NotFound(w, r)
	}
}

// The optional browser extension can only propose links for manual review.
// It never receives the desktop credential or direct access to app actions.
var reviewInbox = make(chan []string, 1)

const linkReceiver = `<!doctype html><meta charset=utf-8><title>RenderLink Bridge</title>
<body style="background:#261c19;color:#fff3e8;font:18px system-ui;padding:8vw">
<h1>RenderLink Bridge</h1><p id=routeList>Keep this tab open only when using the optional browser extension. Return to the RenderLink app to work.</p>
<script>window.addEventListener('renderlink-review',async e=>{
 const r=await fetch('/suggest',{method:'POST',headers:{'X-RenderLink-Review':'1'},body:e.detail})
 document.getElementById('routeList').textContent=r.ok?'Review your links in the RenderLink desktop app.':'Could not send links. Paste them in Models.'
})</script>`

func suggest(w http.ResponseWriter, r *http.Request) {
	var links []string
	if host || r.Header.Get("Origin") != "http://"+ui || r.Header.Get("X-RenderLink-Review") != "1" ||
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(&links) != nil || len(links) == 0 || len(links) > 32 {
		http.Error(w, "Invalid suggestion", 400)
		return
	}
	for _, link := range links {
		if !strings.HasPrefix(link, "https://huggingface.co/") || !strings.HasSuffix(link, ".safetensors") || strings.ContainsAny(link, "?# \r\n\t") {
			http.Error(w, "Public model links only", 400)
			return
		}
	}
	select {
	case reviewInbox <- links:
		w.WriteHeader(202)
	default:
		http.Error(w, "Review pending links first", 409)
	}
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != "--desktop" {
		fmt.Println("Start the RenderLink desktop app.")
		return
	}
	d, e := os.UserConfigDir()
	if host {
		d, e = os.UserCacheDir()
	}
	must(e)
	dir = filepath.Join(d, "RenderLink")
	solo = edition == "solo"
	if solo {
		dir += " Solo"
		configureSolo()
	}
	must(os.MkdirAll(dir, 0700))
	ui = "127.0.0.1:18444"
	l, e := net.Listen("tcp4", ui)
	if e != nil {
		fmt.Println("Port 18444 busy. Close any previous instance.")
		return
	}
	secret = random()
	_ = os.Remove(path("session"))
	if solo {
		if installedSolo() {
			job(launchSolo)
		}
	} else {
		cert := setup()
		addr := gateway
		handler := serveMac
		if host {
			addr = "0.0.0.0:18443"
			handler = servePC
		}
		ln, e := net.Listen("tcp4", addr)
		if e != nil {
			unavailable = true
			message("Port busy: " + addr + ". Quit, close the conflicting app and reopen RenderLink.")
		} else {
			ln = tracker{ln}
			if host {
				ln = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
			}
			go (&http.Server{Handler: http.HandlerFunc(handler), ReadHeaderTimeout: 10 * time.Second}).Serve(ln)
			if host && exists(root()) {
				job(func() error { return start(root()) })
			}
		}
	}
	// Only the parent reads this pipe. No credential in process arguments, URLs or browser history.
	fmt.Println(secret)
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); _ = l.Close() }()
	http.Serve(l, http.HandlerFunc(control))
	if solo {
		mu.Lock()
		stopping = true
		if child != nil {
			_ = child.Process.Kill()
		}
		mu.Unlock()
	}
}
