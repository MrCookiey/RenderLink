package main

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func TestSequenceEstimate(t *testing.T) {
	m := newMeter("video", 2)
	start := time.Now().Add(-100 * time.Second)
	m.start = start
	m.begin(start)
	g := storyGraph("test", "x.png", 1, false, 1, photoOptions{Quality: "ultra"})
	step := func(node string, value, seconds int) renderProgress {
		var ev progressEvent
		ev.Type = "progress"
		ev.Data.Node = node
		ev.Data.Value = float64(value)
		ev.Data.Max = 10
		ev.Data.PromptID = "actual"
		now := start.Add(time.Duration(seconds) * time.Second)
		m.update(ev, "wrong", g, now)
		if m.snapshot(now).Percent != 0 && seconds == 1 {
			t.Fatal("unrelated progress")
		}
		m.update(ev, "actual", g, now)
		return m.snapshot(now)
	}
	if step("13", 1, 1).Remaining != -1 {
		t.Fatal("early ETA")
	}
	a := step("13", 6, 6)
	if a.Remaining <= 0 || a.Percent <= 0 || a.Percent > 25 {
		t.Fatal(a)
	}
	b := step("23", 1, 14)
	if b.Percent <= a.Percent || step("13", 9, 15).Percent != b.Percent {
		t.Fatal("step regression")
	}
	if c := step("44", 6, 23); c.Percent < 42 || c.Percent >= 48 {
		t.Fatal(c)
	}
	m.completeShot(start.Add(30 * time.Second))
	m.begin(start.Add(30 * time.Second))
	if s := m.snapshot(start.Add(40 * time.Second)); s.Remaining != 20 || s.Percent != 48 {
		t.Fatal(s)
	}
	m.completeShot(start.Add(60 * time.Second))
	if m.snapshot(time.Now()).Percent >= 100 {
		t.Fatal("premature completion")
	}
	m.finish(false)
	if s := m.snapshot(time.Now()); !s.Done || s.Percent != 100 || s.Elapsed < 100 {
		t.Fatal(s)
	}
}
func TestProgressFrames(t *testing.T) {
	var b bytes.Buffer
	b.Write([]byte{130, 1, 9, 129, 2, 123, 125})
	msg := `{"type":"progress","data":{"node":"9","value":2,"max":4,"prompt_id":"abc"}}` + strings.Repeat(" ", 150)
	b.Write([]byte{129, 126})
	binary.Write(&b, binary.BigEndian, uint16(len(msg)))
	b.WriteString(msg)
	var e progressEvent
	if !readEvent(&b, &e) || e.Data.PromptID != "abc" {
		t.Fatal("missing sample")
	}
	if readEvent(bytes.NewReader([]byte{129, 127, 255, 255, 255, 255, 255, 255, 255, 255}), &e) {
		t.Fatal("oversized frame")
	}
	m := newMeter("generate", 4)
	m.finish(true)
	if v := m.snapshot(time.Now()); !v.Failed || v.Percent != 0 || v.Done {
		t.Fatal(v)
	}
}
