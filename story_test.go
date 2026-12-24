package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBoardGate(t *testing.T) {
	dashboard(t)
	if action("/story", `{"Story":{"Action":"video","Text":"move","Seconds":1}}`).Code != 409 {
		t.Fatal("video before approval")
	}
	activeBoard.Cards[0] = still{"example.png", "hello"}
	if action("/story", `{"Story":{"Action":"approve"}}`).Code != 200 {
		t.Fatal("approval failed")
	}
	if action("/story", `{"Story":{"Action":"revise","Text":"blue","Strength":0.5}}`).Code != 409 {
		t.Fatal("approved edit")
	}
	boardKey = ""
	loadBoard(peer)
	if !approved(activeBoard, 0) {
		t.Fatal("approval lost")
	}
}
func TestStoryGraph(t *testing.T) {
	ref := "RenderLink/Story/sample.png"
	draft := storyGraph("hello", "", 0, false, 1)
	edit := storyGraph("world", ref, 0, false, .4)
	video := storyGraph("slow", ref, 2, true, 1)
	if draft["8"]["inputs"].(inputs)["length"] != 1 || edit["8"]["class_type"] != "VAEEncode" || edit["9"]["inputs"].(inputs)["denoise"] != .4 {
		t.Fatal("latent")
	}
	if video["8"]["inputs"].(inputs)["length"] != 33 || video["8"]["inputs"].(inputs)["width"] != 832 || video["5"]["inputs"].(inputs)["image"] != ref+" [output]" {
		t.Fatal("reference")
	}
	for _, key := range []string{"10", "11"} {
		b, _ := json.Marshal(video[key])
		if !strings.Contains(string(b), "high_noise") {
			t.Fatal("wrong noise order")
		}
	}
	if video["23"]["inputs"].(inputs)["add_noise"] != "disable" {
		t.Fatal("second stage")
	}
}
