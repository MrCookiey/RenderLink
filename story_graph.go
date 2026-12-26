package main

import (
	"crypto/rand"
	"encoding/binary"
	"strings"
)

type inputs map[string]any
type graph map[string]inputs

func (g graph) add(id, kind string, values inputs) []any {
	g[id] = inputs{"class_type": kind, "inputs": values}
	return []any{id, 0}
}

type photoOptions struct {
	Engine, Quality, Grade string
	FPS                    int
	refs                   []reference
	Negative               string
	Angles                 [4]string
	Creativity             int
}

func photoGraph(prompt, ref string, wide bool, strength float64, opt photoOptions, seed uint32) graph {
	g := graph{}
	w, h := 768, 1344
	if wide {
		w, h = h, w
	}
	model := g.add("1", "CheckpointLoaderSimple", inputs{"ckpt_name": photoModel.name})
	clip, vae := []any{"1", 1}, []any{"1", 2}
	pos := g.add("3", "CLIPTextEncode", inputs{"clip": clip, "text": prompt})
	neg := g.add("4", "CLIPTextEncode", inputs{"clip": clip, "text": opt.Negative})
	var latent []any
	if ref == "" {
		latent = g.add("8", "EmptyLatentImage", inputs{"width": w, "height": h, "batch_size": 1})
		strength = 1
	} else {
		if strings.HasPrefix(ref, "RenderLink/Story/") {
			ref += " [output]"
		}
		img := g.add("5", "LoadImage", inputs{"image": ref})
		scaled := g.add("6", "ImageScale", inputs{"image": img, "upscale_method": "lanczos", "width": w, "height": h, "crop": "center"})
		latent = g.add("8", "VAEEncode", inputs{"pixels": scaled, "vae": vae})
	}
	samples := g.add("9", "KSampler", inputs{"seed": seed, "steps": 28, "cfg": 7 - .03*float64(opt.Creativity), "sampler_name": "dpmpp_2m", "scheduler": "karras", "denoise": strength, "model": model, "positive": pos, "negative": neg, "latent_image": latent})
	pixels := g.add("30", "VAEDecode", inputs{"samples": samples, "vae": vae})
	g.add("31", "SaveImage", inputs{"images": pixels, "filename_prefix": "RenderLink/Story/" + random()[:16]})
	return g
}

func storyGraph(prompt, ref string, seconds int, wide bool, strength float64, opt photoOptions) graph {
	g := graph{}
	var buf [4]byte
	rand.Read(buf[:])
	seed := binary.LittleEndian.Uint32(buf[:])
	if seconds == 0 {
		if opt.Engine == "exact" {
			return exactGraph(ref)
		}
		if opt.Engine == "klein" {
			return kleinGraph(prompt, wide, opt.refs, opt, seed)
		}
		return photoGraph(prompt, ref, wide, strength, opt, seed)
	}
	w, h := 480, 832
	steps, cfg := 4, 1.0
	vaeName := wanFiles[2].name
	if opt.Quality == "cinematic" || opt.Quality == "ultra" {
		w, h = 720, 1280
		steps, cfg = 20, 3.5
	}
	if opt.Quality == "compact" {
		w, h = 704, 1280
		vaeName = studioModels[smallVAE].name
	}
	if wide {
		w, h = h, w
	}
	clip := g.add("1", "CLIPLoader", inputs{"clip_name": wanFiles[1].name, "type": "wan", "device": "default"})
	vae := g.add("2", "VAELoader", inputs{"vae_name": vaeName})
	pos := g.add("3", "CLIPTextEncode", inputs{"clip": clip, "text": prompt})
	neg := g.add("4", "CLIPTextEncode", inputs{"clip": clip, "text": "watermark, subtitles, distorted proportions, blurry, flicker, deformation"})
	var image, samples []any
	if ref != "" {
		image = g.add("5", "LoadImage", inputs{"image": ref + " [output]"})
	}
	fps := 16
	if opt.Quality == "compact" {
		fps = 24
		if solo && opt.FPS > 0 {
			fps = opt.FPS
		}
		m := g.add("10", "UNETLoader", inputs{"unet_name": studioModels[smallWan].name, "weight_dtype": "default"})
		m = g.add("12", "ModelSamplingSD3", inputs{"model": m, "shift": 8})
		latent := g.add("8", "Wan22ImageToVideoLatent", inputs{"vae": vae, "start_image": image, "width": w, "height": h, "length": seconds*fps + 1, "batch_size": 1})
		samples = g.add("13", "KSampler", inputs{"model": m, "latent_image": latent, "positive": pos, "negative": neg, "seed": seed, "cfg": 5, "steps": 20, "sampler_name": "uni_pc", "scheduler": "simple", "denoise": 1})
	} else {
		g.add("8", "WanImageToVideo", inputs{"positive": pos, "negative": neg, "vae": vae, "start_image": image, "length": seconds*16 + 1, "width": w, "height": h, "batch_size": 1})
		samples = []any{"8", 2}
		for i, prefix := range []string{"1", "2"} {
			m := g.add(prefix+"0", "UNETLoader", inputs{"unet_name": wan22Files[i].name, "weight_dtype": "default"})
			if steps == 4 {
				m = g.add(prefix+"1", "LoraLoaderModelOnly", inputs{"model": m, "lora_name": wan22Files[3-i].name, "strength_model": 1})
			}
			m = g.add(prefix+"2", "ModelSamplingSD3", inputs{"model": m, "shift": 5})
			flag := []string{"enable", "disable"}[i]
			samples = g.add(prefix+"3", "KSamplerAdvanced", inputs{"model": m, "positive": []any{"8", 0}, "negative": []any{"8", 1}, "latent_image": samples, "add_noise": flag, "noise_seed": seed, "steps": steps, "cfg": cfg, "sampler_name": "euler", "scheduler": "simple", "start_at_step": i * (steps / 2), "end_at_step": (i + 1) * (steps / 2), "return_with_leftover_noise": flag})
		}
	}
	var pixels []any
	if steps == 4 && fps == 16 {
		pixels = g.add("30", "VAEDecode", inputs{"samples": samples, "vae": vae})
	} else {
		pixels = g.add("30", "VAEDecodeTiled", inputs{"samples": samples, "vae": vae, "tile_size": 512, "overlap": 64, "temporal_size": 32, "temporal_overlap": 8})
	}
	finishVideo(g, pixels, fps, wide, opt.Quality)
	return g
}

func promptEdit(original, change string) string {
	return strings.TrimSpace(change) + ". " + original
}
