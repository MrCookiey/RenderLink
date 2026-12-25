package main

import (
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sync"
	"time"
)

// Only the elapsed time, stage and aggregate numbers reach the dashboard.
type renderProgress struct {
	Action, Stage                               string
	Current, Total, Percent, Elapsed, Remaining int
	Done, Failed                                bool
}

type renderMeter struct {
	mu                                        sync.Mutex
	view                                      renderProgress
	start, shot, first, last                  time.Time
	fraction, firstFraction, completedSeconds float64
}

func newMeter(action string, count int) *renderMeter {
	return &renderMeter{start: time.Now(), view: renderProgress{Action: action, Total: count, Stage: "Checking ComfyUI models", Remaining: -1}}
}
func (m *renderMeter) begin(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.view.Current++
	m.shot = now
	m.first = time.Time{}
	m.fraction = 0
	m.view.Stage = "Submitting to ComfyUI"
}
func (m *renderMeter) stage(s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.view.Stage = s
}
func (m *renderMeter) completeShot(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.completedSeconds += now.Sub(m.shot).Seconds()
	m.fraction = 1
	m.view.Stage = "Preparing output"
}
func (m *renderMeter) snapshot(now time.Time) renderProgress {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.view
	if v.Done || v.Failed {
		return v
	}
	v.Elapsed = int(now.Sub(m.start).Seconds())
	if v.Current == 0 {
		return v
	}
	// Reserve the last 4% for transfer, grading and joining on the Mac.
	v.Percent = int(96 * (float64(v.Current-1) + m.fraction) / float64(v.Total))
	if m.fraction == 1 {
		return v
	}
	var duration float64
	if v.Current > 1 {
		duration = m.completedSeconds / float64(v.Current-1)
	} else if !m.first.IsZero() && m.fraction > m.firstFraction && m.last.Sub(m.first) >= time.Second {
		duration = m.first.Sub(m.shot).Seconds() + m.last.Sub(m.first).Seconds()*(1-m.firstFraction)/(m.fraction-m.firstFraction)
	}
	if duration > 0 {
		left := duration*float64(v.Total-v.Current+1) - now.Sub(m.shot).Seconds()
		if left > 0 {
			v.Remaining = int(math.Ceil(left))
		}
	}
	return v
}
func (m *renderMeter) finish(failed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := &m.view
	v.Elapsed = int(time.Since(m.start).Seconds())
	v.Failed = failed
	v.Done = !failed
	v.Remaining = -1
	if failed {
		v.Stage = "Stopped"
		if v.Current > 0 {
			v.Percent = int(96 * (float64(v.Current-1) + m.fraction) / float64(v.Total))
		}
	} else {
		v.Percent = 100
		v.Stage = "Complete"
	}
}

type progressEvent struct {
	Type string
	Data struct {
		PromptID   string `json:"prompt_id"`
		Node       string
		Value, Max float64
	}
}

func (m *renderMeter) update(ev progressEvent, id string, g graph, now time.Time) {
	d := ev.Data
	if d.PromptID != id || id == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ev.Type == "execution_start" {
		m.view.Stage = "Loading models"
		return
	}
	if ev.Type != "progress" && ev.Type != "executing" {
		return
	}
	f := 0.0
	if ev.Type == "progress" {
		if d.Max <= 0 || d.Value < 0 || d.Value > d.Max {
			return
		}
		f = d.Value / d.Max
	}
	_, ultra := g["44"]
	end := .92
	if ultra {
		end = .70
	}
	var label string
	var fraction float64
	// Stage weights are estimates. The two Wan sampler passes are consecutive.
	switch g[d.Node]["class_type"] {
	case "KSampler", "SamplerCustomAdvanced", "KSamplerAdvanced":
		label = "Sampling"
		if g["23"] != nil {
			if d.Node == "23" {
				f = (1 + f) / 2
				label = "Fine detail"
			} else {
				f /= 2
				label = "Base motion"
			}
		}
		fraction = .04 + (end-.04)*f
	case "VAEDecode", "VAEDecodeTiled":
		label = "Decoding"
		fraction = end + .04*f
	case "ImageUpscaleWithModel":
		label = "Upscaling"
		fraction = .74 + .14*f
	case "FrameInterpolate":
		label = "Smoothing motion"
		fraction = .89 + .08*f
	case "CreateVideo", "SaveVideo", "SaveImage":
		label = "Saving on PC"
		fraction = .98
	default:
		return
	}
	if fraction < m.fraction {
		return
	}
	if ev.Type == "progress" {
		label += fmt.Sprintf(" · %.0f/%.0f", d.Value, d.Max)
		m.last = now
		if m.first.IsZero() {
			m.first = now
			m.firstFraction = fraction
		}
	}
	m.view.Stage = label
	m.fraction = fraction
}

// A separate, read-only event stream for each submission. History remains
// authoritative even if the stream is unavailable or disconnects.
func watchRender(ctx context.Context, p Pair, sid string, g graph, m *renderMeter) (chan string, func()) {
	ids := make(chan string, 1)
	noop := func() {}
	if current() != p {
		return ids, noop
	}
	req, _ := http.NewRequestWithContext(ctx, "GET", endpoint(p)+"/ws?clientId="+sid, nil)
	key := make([]byte, 16)
	rand.Read(key)
	nonce := base64.StdEncoding.EncodeToString(key)
	if !solo {
		req.Header.Set("X-RenderLink", p.Token)
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Key", nonce)
	req.Header.Set("Sec-WebSocket-Version", "13")
	c := client(p)
	c.Timeout = 0
	stream, stop := context.WithCancel(ctx)
	timer := time.AfterFunc(4*time.Second, stop)
	res, err := c.Do(req.WithContext(stream))
	timer.Stop()
	if err != nil {
		stop()
		return ids, noop
	}
	accept := sha1.Sum([]byte(nonce + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if res.StatusCode != 101 || res.Header.Get("Sec-WebSocket-Accept") != base64.StdEncoding.EncodeToString(accept[:]) {
		res.Body.Close()
		stop()
		return ids, noop
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case id := <-ids:
			for {
				var ev progressEvent
				if !readEvent(res.Body, &ev) {
					return
				}
				m.update(ev, id, g, time.Now())
			}
		case <-stream.Done():
		}
	}()
	return ids, func() { stop(); res.Body.Close(); <-done }
}

// ComfyUI sends complete JSON messages interleaved with binary previews.
// Bound each frame and discard previews without buffering them in memory.
func readEvent(r io.Reader, ev *progressEvent) bool {
	for {
		var header [2]byte
		if _, e := io.ReadFull(r, header[:]); e != nil || header[1]&128 != 0 || header[0]&15 == 8 {
			return false
		}
		n := uint64(header[1] & 127)
		if n == 126 {
			var size uint16
			if binary.Read(r, binary.BigEndian, &size) != nil {
				return false
			}
			n = uint64(size)
		} else if n == 127 && binary.Read(r, binary.BigEndian, &n) != nil {
			return false
		}
		if n > 32<<20 {
			return false
		}
		if header[0] != 0x81 || n > 64<<10 {
			if _, e := io.CopyN(io.Discard, r, int64(n)); e != nil {
				return false
			}
			continue
		}
		raw := make([]byte, n)
		if _, e := io.ReadFull(r, raw); e != nil {
			return false
		}
		var msg progressEvent
		if json.Unmarshal(raw, &msg) == nil && msg.Data.PromptID != "" {
			*ev = msg
			return true
		}
	}
}
