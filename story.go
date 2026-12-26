package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type still struct{ File, Prompt string }
type board struct {
	meter    *renderMeter
	Progress *renderProgress `json:",omitempty"`
	photoOptions
	Prompt, Motion, Status, Final string
	Wide, Working                 bool
	Cards                         [4]still
	Undo                          [4]still
	Order                         []int
	Shots                         []string
	Missing                       []string
}
type storyRequest struct {
	photoOptions
	Photo                      []byte
	References                 []reference
	Action, Text, Look, Source string
	Project                    string
	Index, Seconds             int
	Wide                       bool
	Strength                   float64
}

var storyLock sync.Mutex
var activeBoard board
var boardKey string
var storyRunning bool

func saveBoard(b board) {
	storyLock.Lock()
	defer storyLock.Unlock()
	activeBoard = b
	data, _ := json.Marshal(b)
	tmp := path(boardKey + ".tmp")
	if os.WriteFile(tmp, data, 0600) == nil {
		os.Rename(tmp, path(boardKey))
	}
}
func loadBoard(p Pair) {
	key := "story-" + digest([]byte(p.Pin)) + ".json"
	if boardKey == key {
		return
	}
	boardKey = key
	activeBoard = board{}
	if data, e := os.ReadFile(path(key)); e == nil {
		json.Unmarshal(data, &activeBoard)
	}
	if activeBoard.Working {
		activeBoard.Status = "Previous session interrupted. Check Render studio before retrying."
	}
	activeBoard.Working = false
}
func approved(b board, i int) bool {
	for _, v := range b.Order {
		if v == i {
			return true
		}
	}
	return false
}
func sendBoard(w http.ResponseWriter, b board) {
	if b.meter != nil {
		v := b.meter.snapshot(time.Now())
		b.Progress = &v
	}
	json.NewEncoder(w).Encode(struct {
		board
		Looks []colourLook
	}{b, colourLooks})
}
func storyControl(w http.ResponseWriter, r *http.Request, p Pair, a storyRequest) {
	if solo && a.Action == "video" && (a.Quality != "compact" || a.Seconds > 2) {
		http.Error(w, "Choose a one or two second 5B shot.", 400)
		return
	}
	if host || (!solo && !valid(p)) || unavailable {
		http.Error(w, "Open Storyboard on the paired Mac.", 409)
		return
	}
	keyPair := p
	if solo && a.Project != "" {
		if len(a.Project) > 64 {
			http.Error(w, "Invalid project", 400)
			return
		}
		keyPair.Pin = "solo-project-" + a.Project
	}
	if a.FPS != 0 && (!solo || (a.FPS != 8 && a.FPS != 12 && a.FPS != 16 && a.FPS != 24)) {
		http.Error(w, "Unsupported frame rate", 400)
		return
	}
	storyLock.Lock()
	if storyRunning && boardKey != "story-"+digest([]byte(keyPair.Pin))+".json" {
		storyLock.Unlock()
		http.Error(w, "Wait for the previous board.", 409)
		return
	}
	loadBoard(keyPair)
	b := activeBoard
	b.Working = storyRunning
	if a.Action == "" {
		storyLock.Unlock()
		sendBoard(w, b)
		return
	}
	fail := func(s string) { storyLock.Unlock(); http.Error(w, s, 409) }
	if storyRunning {
		fail("A storyboard job is running.")
		return
	}
	i := a.Index
	if i < 0 || i >= 4 {
		fail("Choose an image.")
		return
	}
	a.Text = strings.TrimSpace(a.Text)
	if len(a.Text) > 2400 {
		fail("Shorten your prompt.")
		return
	}
	if !validOptions(a) {
		fail("Check the engine, reference photos and video preset.")
		return
	}
	if len(a.Negative) > 2400 || a.Creativity < 0 || a.Creativity > 100 {
		fail("Check negative prompt and creativity.")
		return
	}
	for _, v := range a.Angles {
		if len(v) > 120 {
			fail("Invalid angle.")
			return
		}
	}
	switch a.Action {
	case "enhance":
		storyLock.Unlock()
		enhancePrompt(w, r, a.Text)
		return
	case "upscale":
		storyLock.Unlock()
		exportPhoto(w, r, p, b.Cards[i].File)
		return
	case "approve":
		if b.Cards[i].File == "" {
			fail("Wait for the image.")
			return
		}
		if approved(b, i) {
			var order []int
			for _, v := range b.Order {
				if v != i {
					order = append(order, v)
				}
			}
			b.Order = order
		} else {
			b.Order = append(append([]int{}, b.Order...), i)
		}
	case "undo", "revise", "colour":
		if approved(b, i) {
			fail("Unapprove this image before changing it.")
			return
		}
		if a.Action == "colour" {
			if a.Source == "" || a.Source != b.Cards[i].File || findLook(a.Look) == nil || a.Strength <= 0 || a.Strength > 1 {
				fail("Choose a current still, colour and strength.")
				return
			}
		} else if a.Action == "undo" {
			if b.Undo[i].File == "" {
				fail("No previous version.")
				return
			}
			b.Cards[i], b.Undo[i] = b.Undo[i], b.Cards[i]
		} else if b.Cards[i].File == "" || a.Text == "" || a.Strength < 0.2 || a.Strength > 0.9 {
			fail("Choose an image and describe your changes.")
			return
		}
	case "generate":
		if a.Engine == "exact" && a.Text == "" {
			a.Text = "Original photo"
		}
		if a.Text == "" {
			fail("Describe the images first.")
			return
		}
	case "video":
		if a.Quality == "ultra" && a.Seconds > 2 {
			fail("Choose 1 or 2 seconds per Ultra shot to limit memory use.")
			return
		}
		if a.Text == "" || len(b.Order) == 0 || a.Seconds < 1 || a.Seconds > 5 {
			fail("Approve images, choose 1–5 seconds and describe the motion.")
			return
		}
	case "reveal":
		storyLock.Unlock()
		if b.Final != "" && filepath.Base(b.Final) == b.Final {
			exec.Command("/usr/bin/open", "-R", filepath.Join(movieDir(), b.Final)).Run()
		}
		sendBoard(w, b)
		return
	default:
		fail("Unknown action.")
		return
	}
	storyRunning = true
	storyLock.Unlock()
	b.meter = nil
	b.Status = ""
	b.Missing = nil
	if a.Action == "approve" || a.Action == "undo" {
		saveBoard(b)
		storyLock.Lock()
		storyRunning = false
		storyLock.Unlock()
	} else {
		count := 1
		if a.Action == "generate" && a.Engine != "exact" {
			count = 4
		}
		if a.Action == "video" {
			count = len(b.Order)
		}
		b.meter = newMeter(a.Action, count)
		b.Working = true
		b.Status = "Checking ComfyUI models…"
		saveBoard(b)
		go func() {
			result := b
			e := runStory(&result, p, a)
			result.meter.finish(e != nil)
			if e != nil {
				result.Status = e.Error()
			}
			result.Working = false
			saveBoard(result)
			storyLock.Lock()
			storyRunning = false
			storyLock.Unlock()
		}()
	}
	sendBoard(w, b)
}

// Requests go only to the selected local or pinned engine. Never automatically retry a submission.
func storyHTTP(ctx context.Context, p Pair, route string, data any) (*http.Response, error) {
	if current() != p {
		return nil, errors.New("Pairing changed. Check Render studio before retrying.")
	}
	var body io.Reader
	method := "GET"
	contentType := "application/json"
	if form, ok := data.(*photoForm); ok {
		body = &form.Buffer
		contentType = form.contentType
		method = "POST"
	} else if data != nil {
		raw, _ := json.Marshal(data)
		body = bytes.NewReader(raw)
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint(p)+route, body)
	if e != nil {
		return nil, e
	}
	if !solo {
		req.Header.Set("X-RenderLink", p.Token)
	}
	req.Header.Set("Content-Type", contentType)
	c := client(p)
	c.Timeout = 120 * time.Second
	res, e := c.Do(req)
	if e != nil {
		return nil, errors.New("Connection lost. Check the ComfyUI queue before retrying.")
	}
	if res.StatusCode != 200 {
		defer res.Body.Close()
		var reason struct{ Error struct{ Message string } }
		json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&reason)
		return nil, fmt.Errorf("ComfyUI %d. %s Check the queue and installed models.", res.StatusCode, reason.Error.Message)
	}
	return res, nil
}
func readStory(ctx context.Context, p Pair, route string, data, out any) error {
	r, e := storyHTTP(ctx, p, route, data)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(out)
}

type storyOutput struct{ Filename, Subfolder, Type string }

func submitStory(ctx context.Context, p Pair, g graph, ext string, meter *renderMeter) (string, error) {
	meter.begin(time.Now())
	sid := random()
	ids, closeEvents := watchRender(ctx, p, sid, g, meter)
	defer closeEvents()
	var id struct {
		ID string `json:"prompt_id"`
	}
	if e := readStory(ctx, p, "/prompt", inputs{"prompt": g, "client_id": sid}, &id); e != nil {
		return "", e
	}
	if !segment.MatchString(id.ID) {
		return "", errors.New("Submission unconfirmed. Check Render studio.")
	}

	meter.stage("Waiting for ComfyUI progress")
	ids <- id.ID
	// Read only the save node. Other nodes can emit arbitrary metadata.
	for {
		var h map[string]struct {
			Outputs map[string]json.RawMessage
			Status  struct {
				State string `json:"status_str"`
			}
		}
		if e := readStory(ctx, p, "/history/"+id.ID, nil, &h); e != nil {
			return "", e
		}
		if item, ok := h[id.ID]; ok {
			if item.Status.State == "error" {
				return "", errors.New("ComfyUI failed job " + id.ID + ". See ComfyUI history. Try a shorter shot if memory ran out.")
			}
			var files map[string]json.RawMessage
			json.Unmarshal(item.Outputs["31"], &files)
			for _, k := range []string{"images", "videos", "gifs"} {
				var list []storyOutput
				json.Unmarshal(files[k], &list)
				for _, f := range list {
					if f.Type == "output" && strings.ReplaceAll(f.Subfolder, "\\", "/") == "RenderLink/Story" && segment.MatchString(f.Filename) && strings.HasSuffix(f.Filename, ext) {
						meter.completeShot(time.Now())
						return "RenderLink/Story/" + f.Filename, nil
					}
				}
			}
			return "", errors.New("No saved " + ext + " in ComfyUI history for " + id.ID)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
}
func movieDir() string {
	home, _ := os.UserHomeDir()
	if solo {
		return filepath.Join(home, "Movies", "RenderLink Solo")
	}
	return filepath.Join(home, "Movies", "RenderLink")
}
func copyShot(ctx context.Context, p Pair, file, dst string) error {
	r, e := storyHTTP(ctx, p, "/view?"+url.Values{"filename": {filepath.Base(file)}, "subfolder": {"RenderLink/Story"}, "type": {"output"}}.Encode(), nil)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	f, e := os.Create(dst)
	if e != nil {
		return e
	}
	n, e := io.Copy(f, io.LimitReader(r.Body, 512<<20))
	closeErr := f.Close()
	if e != nil || closeErr != nil || n <= 0 || n >= 512<<20 || r.ContentLength >= 0 && r.ContentLength != n {
		return errors.New("Incomplete clip. Original saved on ComfyUI.")
	}
	return nil
}

func modelSource(m wanFile) string {
	link := m.url()
	for _, item := range studioModels {
		if item.name == m.name {
			link = item.link
		}
	}
	if m == photoModel {
		link = photoURL
	}
	if strings.HasPrefix(m.name, "wan2.2_") {
		link = wan22Base + m.folder + "/" + m.name
	}
	return link
}

func runStory(b *board, p Pair, a storyRequest) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Hour)
	defer cancel()
	if a.Action == "colour" {
		return colourShot(ctx, b, p, a)
	}
	if a.Action == "revise" {
		a.Engine = b.Engine
		if a.Engine == "exact" {
			a.Engine = "realvis"
		}
	}
	var nodes []string
	if a.Action == "video" {
		switch a.Quality {
		case "ultra":
			nodes = []string{"FrameInterpolate", "FrameInterpolationModelLoader", "ImageUpscaleWithModel"}
		case "compact":
			nodes = []string{"Wan22ImageToVideoLatent"}
		}
	} else if a.Engine == "klein" {
		nodes = []string{"Flux2Scheduler", "EmptyFlux2LatentImage", "ReferenceLatent"}
	}
	for _, name := range nodes {
		var info map[string]json.RawMessage
		if err := readStory(ctx, p, "/object_info/"+name, nil, &info); err != nil {
			return err
		}
		if len(info[name]) == 0 {
			return fmt.Errorf("ComfyUI lacks %s. Update ComfyUI and restart it, or select another preset.", name)
		}
	}
	models := modelsFor(a)
	catalogs := map[string][]string{}
	for _, m := range models {
		if _, ok := catalogs[m.folder]; !ok {
			var names []string
			if e := readStory(ctx, p, "/models/"+m.folder, nil, &names); e != nil {
				return e
			}
			catalogs[m.folder] = names
		}
		found := false
		for _, name := range catalogs[m.folder] {
			if name == m.name {
				found = true
			}
		}
		if !found {
			b.Missing = append(b.Missing, modelSource(m))
		}
	}
	if len(b.Missing) > 0 {
		return errors.New("Missing models on ComfyUI. Review the downloads, then retry.")
	}
	switch a.Action {
	case "generate":
		ref := ""
		if len(a.Photo) > 0 {
			var err error
			ref, err = uploadPhoto(ctx, p, a.Photo, a.Wide)
			if err != nil {
				return err
			}
		}
		for i, r := range a.References {
			b.Status = fmt.Sprintf("Preparing reference %d of %d", i+1, len(a.References))
			saveBoard(*b)
			b.meter.stage(b.Status)
			name, err := uploadReference(ctx, p, r.Photo, a.Wide, true)
			if err != nil {
				return err
			}
			a.References[i].file = name
			a.References[i].Photo = nil
		}
		draft := board{meter: b.meter, photoOptions: a.photoOptions, Prompt: a.Text, Wide: a.Wide, Working: true}
		a.refs = a.References
		count := 4
		if a.Engine == "exact" {
			count = 1
		}
		for i := 0; i < count; i++ {
			b.Status = fmt.Sprintf("ComfyUI · Preparing image %d of %d", i+1, count)
			saveBoard(*b)
			prompt := a.Text
			if a.Engine != "exact" && a.Angles[i] != "" {
				prompt = promptEdit(a.Angles[i], prompt)
			}
			file, e := submitStory(ctx, p, storyGraph(prompt, ref, 0, a.Wide, .25+.006*float64(a.Creativity), a.photoOptions), ".png", b.meter)
			if e != nil {
				return e
			}
			draft.Cards[i] = still{file, prompt}
			*b = draft
		}
		b.Status = "Choose your favorites or revise an image."
	case "revise":
		i := a.Index
		old := b.Cards[i]
		text := promptEdit(old.Prompt, a.Text)
		if a.Engine == "klein" {
			a.refs = []reference{{Role: "subject", Influence: "strong", file: old.File + " [output]"}}
			a.Creativity = int(a.Strength * 100)
			text = promptEdit(text, "Revise the supplied photograph. Keep unchanged details consistent.")
		}
		b.Status = fmt.Sprintf("ComfyUI · Revising image %d", i+1)
		saveBoard(*b)
		file, e := submitStory(ctx, p, storyGraph(text, old.File, 0, b.Wide, a.Strength, a.photoOptions), ".png", b.meter)
		if e != nil {
			return e
		}
		b.Undo[i] = old
		b.Cards[i] = still{file, text}
		b.Status = "Review the new version before approving."
	case "video":
		return runMovie(ctx, b, p, a)
	}
	return nil
}

func runMovie(ctx context.Context, b *board, p Pair, a storyRequest) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	tool := filepath.Join(filepath.Dir(exe), "StoryExport")
	if _, e = os.Stat(tool); e != nil {
		return errors.New("Use the packaged Mac app for MP4 export.")
	}
	dest := movieDir()
	if e = os.MkdirAll(dest, 0700); e != nil {
		return e
	}
	work, e := os.MkdirTemp(dest, ".shots-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(work)
	b.Shots = nil
	b.Final = ""
	b.Motion = a.Text
	b.Quality = a.Quality
	b.Grade = a.Grade
	var clips []string
	var tasks sync.WaitGroup
	defer tasks.Wait()
	errs := make(chan error, 4)
	for j, i := range b.Order {
		select {
		case err := <-errs:
			return err
		default:
		}
		b.Status = fmt.Sprintf("ComfyUI · Rendering shot %d of %d", j+1, len(b.Order))
		if j > 0 {
			b.Status += "   /   Mac · Preparing earlier shots"
		}
		saveBoard(*b)
		file, e := submitStory(ctx, p, storyGraph(a.Text, b.Cards[i].File, a.Seconds, b.Wide, 1, a.photoOptions), ".mp4", b.meter)
		if e != nil {
			return e
		}
		b.Shots = append(b.Shots, file)
		raw := filepath.Join(work, fmt.Sprintf("raw-%d.mp4", j))
		hd := filepath.Join(work, fmt.Sprintf("hd-%d.mp4", j))
		clips = append(clips, hd)
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			if e := copyShot(ctx, p, file, raw); e != nil {
				errs <- e
				return
			}
			if e := exec.CommandContext(ctx, tool, "scale", raw, hd, a.Quality, a.Grade, fmt.Sprint(a.FPS)).Run(); e != nil {
				errs <- errors.New("Mac HD conversion failed. Original clips remain in Render studio.")
			}
		}()
	}
	b.Status = "Mac · Finishing HD video…"
	b.meter.stage("Mac · Preparing clips")
	saveBoard(*b)
	tasks.Wait()
	select {
	case err := <-errs:
		return err
	default:
	}
	name := "Story-" + time.Now().Format("20060102-150405") + "-" + random()[:6] + ".mp4"
	b.meter.stage("Mac · Joining clips")
	tmp := filepath.Join(work, "complete.mp4")
	if e := exec.CommandContext(ctx, tool, append([]string{"join", tmp}, clips...)...).Run(); e != nil {
		return errors.New("Mac export failed. Original clips remain in Render studio.")
	}
	if e := os.Rename(tmp, filepath.Join(dest, name)); e != nil {
		return e
	}
	b.Final = name
	b.Status = "Saved in Movies / " + filepath.Base(dest) + " / " + name
	return nil
}

func enhancePrompt(w http.ResponseWriter, r *http.Request, text string) {
	exe, err := os.Executable()
	if err != nil || text == "" {
		http.Error(w, "Enter a scene first.", 400)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(exe), "StoryExport"), "enhance")
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.Output()
	if err != nil || len(bytes.TrimSpace(out)) == 0 {
		http.Error(w, "Prompt enhancement needs macOS 26 or later with Apple Intelligence ready. Your original prompt is unchanged.", 409)
		return
	}
	json.NewEncoder(w).Encode(strings.TrimSpace(string(out)))
}
