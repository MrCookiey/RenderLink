package main

import (
	"encoding/json"
	"image"
	"image/color"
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
	draft := storyGraph("hello", "", 0, false, 1, photoOptions{})
	edit := storyGraph("world", ref, 0, false, .4, photoOptions{})
	video := storyGraph("slow", ref, 2, true, 1, photoOptions{})
	if draft["8"]["inputs"].(inputs)["height"] != 1344 || edit["8"]["class_type"] != "VAEEncode" || edit["9"]["inputs"].(inputs)["denoise"] != .4 {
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

func TestPhotoSettings(t *testing.T) {
	g := storyGraph("car", "RenderLink-sample.png", 0, true, .35, photoOptions{Negative: "neon", Creativity: 50})
	if g["1"]["inputs"].(inputs)["ckpt_name"] != photoModel.name || g["6"]["inputs"].(inputs)["width"] != 1344 || g["5"]["inputs"].(inputs)["image"] != "RenderLink-sample.png" || g["4"]["inputs"].(inputs)["text"] != "neon" || g["9"]["inputs"].(inputs)["cfg"] != 5.5 {
		t.Fatal(g)
	}
	if _, err := uploadPhoto(t.Context(), Pair{}, []byte("invalid"), false); err == nil {
		t.Fatal("bad upload")
	}
	dashboard(t)
	if action("/story", `{"Story":{"Action":"generate","Text":"car","Creativity":101}}`).Code != 409 {
		t.Fatal("bad slider")
	}
}

func TestLite2x(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 5, 5))
	for y := range 5 {
		for x := range 5 {
			im.SetRGBA(x, y, color.RGBA{100, 50, 0, 255})
		}
	}
	im.SetRGBA(3, 2, color.RGBA{200, 50, 0, 255})
	out := lite2x(t.Context(), im)
	// Reference outputs from Reels Factory Lite.predict for this patch.
	for i, v := range []uint8{79, 123, 79, 119} {
		if out.RGBAAt(4+i%2, 4+i/2) != (color.RGBA{v, 50, 0, 255}) {
			t.Fatal(i, out.RGBAAt(4+i%2, 4+i/2))
		}
	}
}

func TestReferenceConditioning(t *testing.T) {
	a := storyRequest{Action: "generate", photoOptions: photoOptions{Engine: "klein"}}
	for i := range 6 {
		r := reference{Role: "subject", Influence: "balanced", Photo: []byte{1}, file: "test.png"}
		if i == 1 {
			r.Role = "style"
		}
		a.References = append(a.References, r)
	}
	if !validOptions(a) || len(modelsFor(a)) != 3 {
		t.Fatal("references rejected")
	}
	g := kleinGraph("New scene", false, a.References, a.photoOptions, 42)
	if g["8"]["class_type"] != "EmptyFlux2LatentImage" || g["1052"]["class_type"] != "ReferenceLatent" || !strings.Contains(g["4"]["inputs"].(inputs)["text"].(string), "palette") {
		t.Fatal("references not applied")
	}
	a.References = append(a.References, a.References[0])
	if validOptions(a) {
		t.Fatal("too many references")
	}
	a.References = a.References[:1]
	a.References[0].Role = "invalid"
	if validOptions(a) {
		t.Fatal("unexpected role")
	}
	if len(exactGraph("photo.png")) != 2 {
		t.Fatal("exact photo should bypass generation")
	}
}
func TestVideoPresets(t *testing.T) {
	for _, v := range []struct {
		q                    string
		w, fps, steps, files int
	}{{"draft", 480, 16, 4, 6}, {"cinematic", 720, 16, 20, 4}, {"compact", 704, 24, 20, 3}, {"ultra", 720, 32, 20, 6}} {
		o := photoOptions{Quality: v.q}
		g := storyGraph("Move", "RenderLink/Story/a.png", 1, false, 1, o)
		if len(modelsFor(storyRequest{Action: "video", photoOptions: o})) != v.files || g["8"]["inputs"].(inputs)["width"] != v.w || g["32"]["inputs"].(inputs)["fps"] != v.fps || g["13"]["inputs"].(inputs)["steps"] != v.steps {
			t.Fatal(v.q)
		}
		if (v.q == "draft") != (g["11"] != nil) {
			t.Fatal("wrong LoRA", v.q)
		}
		if v.q == "ultra" && (g["44"]["class_type"] != "FrameInterpolate" || g["42"]["inputs"].(inputs)["height"] != 1920) {
			t.Fatal("ultra processing")
		}
	}
}
