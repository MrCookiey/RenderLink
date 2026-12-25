package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	urlpath "path"
	"runtime"
	"sync"
)

type photoForm struct {
	bytes.Buffer
	contentType string
}

func uploadPhoto(ctx context.Context, p Pair, data []byte, wide bool) (string, error) {
	return uploadReference(ctx, p, data, wide, false)
}
func uploadReference(ctx context.Context, p Pair, data []byte, wide, flexible bool) (string, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	w, h := 768, 1344
	if wide {
		w, h = h, w
	}
	if flexible {
		w, h = cfg.Width, cfg.Height
		if w < 16 || h < 16 || w > 1024 || h > 1024 || w%16 != 0 || h%16 != 0 {
			return "", errors.New("Invalid reference dimensions.")
		}
	}
	if err != nil || cfg.Width != w || cfg.Height != h {
		return "", errors.New("Check the reference photo crop.")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", errors.New("Invalid reference PNG.")
	}
	return uploadPixels(ctx, p, img)
}
func uploadPixels(ctx context.Context, p Pair, img image.Image) (string, error) {
	var err error
	name := "RenderLink-" + random() + ".png"
	form := new(photoForm)
	writer := multipart.NewWriter(&form.Buffer)
	form.contentType = writer.FormDataContentType()
	field, err := writer.CreateFormFile("image", name)
	if err != nil || png.Encode(field, img) != nil || writer.Close() != nil {
		return "", errors.New("Could not prepare the photo.")
	}
	var result struct{ Name, Subfolder, Type string }
	if err = readStory(ctx, p, "/upload/image", form, &result); err != nil {
		return "", err
	}
	if result.Name != name || result.Subfolder != "" || result.Type != "input" {
		return "", errors.New("ComfyUI did not confirm the reference file.")
	}
	return name, nil
}

//go:embed integrations/ReelsFactory/Lite2x.json
var liteWeights []byte

// Match Reels Factory's shared RGB subpixel network. The bias-free layers
// allow computation in byte units. Each worker owns disjoint output rows.
func lite2x(ctx context.Context, src image.Image) *image.RGBA {
	var weights [][][]float32
	if err := json.Unmarshal(liteWeights, &weights); err != nil {
		panic(err)
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	in := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(in, in.Bounds(), src, src.Bounds().Min, draw.Src)
	dst := image.NewRGBA(image.Rect(0, 0, 2*w, 2*h))
	var group sync.WaitGroup
	workers := min(h, runtime.GOMAXPROCS(0), 8)
	for job := 0; job < workers; job++ {
		group.Go(func() {
			for y := job; y < h; y += workers {
				if ctx.Err() != nil {
					return
				}
				for x := 0; x < w; x++ {
					var indices [25]int
					for j := range indices {
						indices[j] = in.PixOffset(max(0, min(w-1, x+j%5-2)), max(0, min(h-1, y+j/5-2)))
					}
					offset := dst.PixOffset(2*x, 2*y)
					offsets := [4]int{offset, offset + 4, offset + dst.Stride, offset + dst.Stride + 4}
					for _, o := range offsets {
						dst.Pix[o+3] = 255
					}
					for c := range 3 {
						center := float32(in.Pix[indices[12]+c])
						var hidden [128]float32
						for j, index := range indices {
							diff := float32(in.Pix[index+c]) - center
							if diff != 0 {
								for k, v := range weights[0][j] {
									hidden[k] += diff * v
								}
							}
						}
						var residual [4]float32
						for k, z := range hidden {
							if z > 0 {
								for q, v := range weights[1][k] {
									residual[q] += z * v
								}
							}
						}
						for q, o := range offsets {
							dst.Pix[o+c] = byte(min(255, max(0, center+residual[q]+.5)))
						}
					}
				}
			}
		})
	}
	group.Wait()
	return dst
}

var upscaleLock sync.Mutex

func exportPhoto(w http.ResponseWriter, r *http.Request, p Pair, file string) {
	if file == "" || !upscaleLock.TryLock() {
		http.Error(w, "Choose a finished still and wait for any current export.", 409)
		return
	}
	defer upscaleLock.Unlock()
	img, err := storyPixels(r.Context(), p, file)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	result := lite2x(r.Context(), img)
	if r.Context().Err() != nil {
		return
	}
	w.Header().Set("Content-Type", "image/png")
	png.Encode(w, result)
}

func storyPixels(ctx context.Context, p Pair, file string) (image.Image, error) {
	q := url.Values{"filename": {urlpath.Base(file)}, "type": {"output"}, "subfolder": {"RenderLink/Story"}}
	res, err := storyHTTP(ctx, p, "/view?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 12<<20))
	cfg, e := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || e != nil || cfg.Width > 1344 || cfg.Height > 1344 || cfg.Width*cfg.Height > 768*1344 {
		return nil, errors.New("Expected a storyboard PNG on ComfyUI.")
	}
	img, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, errors.New("Incomplete PNG on ComfyUI.")
	}
	return img, nil
}
