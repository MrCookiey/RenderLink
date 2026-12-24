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
	Negative   string
	Angles     [4]string
	Creativity int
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
		return photoGraph(prompt, ref, wide, strength, opt, seed)
	}
	w, h := 480, 832
	if wide {
		w, h = h, w
	}
	clip := g.add("1", "CLIPLoader", inputs{"clip_name": wanFiles[1].name, "type": "wan", "device": "default"})
	vae := g.add("2", "VAELoader", inputs{"vae_name": wanFiles[2].name})
	pos := g.add("3", "CLIPTextEncode", inputs{"clip": clip, "text": prompt})
	neg := g.add("4", "CLIPTextEncode", inputs{"clip": clip, "text": "watermark, subtitles, distorted proportions, blurry, flicker, deformation"})
	var image, samples []any
	if ref != "" {
		image = g.add("5", "LoadImage", inputs{"image": ref + " [output]"})
	}
	g.add("8", "WanImageToVideo", inputs{"positive": pos, "negative": neg, "vae": vae, "start_image": image, "length": seconds*16 + 1, "width": w, "height": h, "batch_size": 1})
	samples = []any{"8", 2}
	for i, prefix := range []string{"1", "2"} {
		m := g.add(prefix+"0", "UNETLoader", inputs{"unet_name": wan22Files[i].name, "weight_dtype": "default"})
		m = g.add(prefix+"1", "LoraLoaderModelOnly", inputs{"model": m, "lora_name": wan22Files[3-i].name, "strength_model": 1})
		m = g.add(prefix+"2", "ModelSamplingSD3", inputs{"model": m, "shift": 5})
		flag := []string{"enable", "disable"}[i]
		samples = g.add(prefix+"3", "KSamplerAdvanced", inputs{"model": m, "positive": []any{"8", 0}, "negative": []any{"8", 1}, "latent_image": samples, "add_noise": flag, "noise_seed": seed, "steps": 4, "cfg": 1, "sampler_name": "euler", "scheduler": "simple", "start_at_step": i * 2, "end_at_step": (i + 1) * 2, "return_with_leftover_noise": flag})
	}
	pixels := g.add("30", "VAEDecode", inputs{"samples": samples, "vae": vae})
	prefix := "RenderLink/Story/" + random()[:16]
	v := g.add("32", "CreateVideo", inputs{"images": pixels, "fps": 16})
	g.add("31", "SaveVideo", inputs{"video": v, "filename_prefix": prefix, "format": "mp4", "codec": "h264"})
	return g
}

func promptEdit(original, change string) string {
	return strings.TrimSpace(change) + ". " + original
}
