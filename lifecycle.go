package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

// A pairing change closes HTTP and upgraded WebSocket connections alike.
type tracked struct {
	net.Conn
	once sync.Once
}

var sessions = map[*tracked]bool{}
var sessionMu sync.Mutex

func (c *tracked) Close() error {
	c.once.Do(func() { sessionMu.Lock(); delete(sessions, c); sessionMu.Unlock() })
	return c.Conn.Close()
}

type tracker struct{ net.Listener }

func (t tracker) Accept() (net.Conn, error) {
	c, e := t.Listener.Accept()
	if e != nil {
		return nil, e
	}
	v := &tracked{Conn: c}
	sessionMu.Lock()
	sessions[v] = true
	sessionMu.Unlock()
	return v, nil
}
func disconnect() {
	sessionMu.Lock()
	old := sessions
	sessions = map[*tracked]bool{}
	sessionMu.Unlock()
	for c := range old {
		c.Close()
	}
	resetTransport()
}
func save(p Pair) error {
	f, e := os.CreateTemp(dir, ".pair-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(p)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path("pair.json"))
}
func change(w http.ResponseWriter, a *Pair, ip string, forget bool) {
	mu.Lock()
	defer mu.Unlock()
	p := peer
	msg := "Connection saved"
	switch {
	case forget && host:
		p.Token = random()
		msg = "Pairing revoked. Connections closed."
	case forget:
		p = Pair{}
		msg = "PC forgotten. Connections closed."
	case a != nil && valid(*a) && ip == "":
		p = *a
	case a == nil && ip != "":
		p.IP = ip
	default:
		http.Error(w, "Invalid pairing file or address", 400)
		return
	}
	if !forget && !valid(p) {
		http.Error(w, "Invalid pairing file or address", 400)
		return
	}
	if e := save(p); e != nil {
		note = "Save failed. Previous pairing remains active."
		http.Error(w, note, 500)
		return
	}
	peer = p
	note = msg
	disconnect()
}

var poolMu sync.Mutex
var cached *http.Transport
var cachedPair Pair

func resetTransport() {
	poolMu.Lock()
	defer poolMu.Unlock()
	if cached != nil {
		cached.CloseIdleConnections()
		cached = nil
	}
}
func pooled(p Pair) *http.Transport {
	poolMu.Lock()
	defer poolMu.Unlock()
	if cached == nil || cachedPair != p {
		if cached != nil {
			cached.CloseIdleConnections()
		}
		cached = transport(p)
		cachedPair = p
	}
	return cached
}

var stopping bool
var restarts int

func recoverChild(folder string, delay time.Duration) {
	time.Sleep(delay)
	mu.Lock()
	retry := !stopping && child == nil && !busy
	mu.Unlock()
	if retry {
		job(func() error { return start(folder) })
	}
}
func idle() error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", local+"/queue", nil)
	r, e := client(Pair{}).Do(req)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	var q struct{ Queue_running, Queue_pending []json.RawMessage }
	if r.StatusCode != 200 || json.NewDecoder(r.Body).Decode(&q) != nil || q.Queue_running == nil || q.Queue_pending == nil {
		return errors.New("Cannot verify queue. Leave ComfyUI running.")
	}
	if len(q.Queue_running)+len(q.Queue_pending) > 0 {
		return errors.New("Jobs are running or queued. Wait or leave ComfyUI running.")
	}
	return nil
}
func quit(w http.ResponseWriter, leave bool) {
	mu.Lock()
	defer mu.Unlock()
	if busy {
		http.Error(w, "Wait for setup to finish.", 409)
		return
	}
	if child != nil && !leave {
		if e := idle(); e != nil {
			http.Error(w, e.Error(), 409)
			return
		}
		if e := child.Process.Kill(); e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
	}
	stopping = true
	go func() { time.Sleep(250 * time.Millisecond); os.Exit(0) }()
}
