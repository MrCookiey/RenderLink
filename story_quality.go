package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Public model files are pinned independently of the URL returned by a template.
var studioModels = []struct {
	wanFile
	link string
}{
	{wanFile{"diffusion_models", "flux-2-klein-4b-fp8.safetensors", "97ed34fe0567e436200f2faee3939b88f2b5d99f8af2a4dc16532c4245c0ccb6"}, "https://huggingface.co/black-forest-labs/FLUX.2-klein-4b-fp8/resolve/main/flux-2-klein-4b-fp8.safetensors"},
	{wanFile{"text_encoders", "qwen_3_4b.safetensors", "6c671498573ac2f7a5501502ccce8d2b08ea6ca2f661c458e708f36b36edfc5a"}, "https://huggingface.co/Comfy-Org/Z-Image-Turbo/resolve/main/split_files/text_encoders/qwen_3_4b.safetensors"},
	{wanFile{"vae", "flux2-vae.safetensors", "d64f3a68e1cc4f9f4e29b6e0da38a0204fe9a49f2d4053f0ec1fa1ca02f9c4b5"}, "https://huggingface.co/Comfy-Org/Flux-2-Dev/resolve/main/split_files/vae/flux2-vae.safetensors"},
	{wanFile{"frame_interpolation", "rife_v4.26.safetensors", "151874592c877740e5db11522f4514df569eeafb0a0fcb2696f16e9e8d317c94"}, "https://huggingface.co/Comfy-Org/Frame-Interpolation/resolve/main/frame_interpolation/rife_v4.26.safetensors"},
	{wanFile{"vae", "wan2.2_vae.safetensors", "e40321bd36b9709991dae2530eb4ac303dd168276980d3e9bc4b6e2b75fed156"}, "https://huggingface.co/Comfy-Org/Wan-2.2/resolve/main/split_files/vae/wan2.2_vae.safetensors"},
	{wanFile{"diffusion_models", "wan2.2_ti2v_5B_fp16.safetensors", "456f901338bd9eadbded3828b819109a9b68e8a525ca5cf8d0049a69fcfeca1e"}, "https://huggingface.co/Comfy-Org/Wan-2.2/resolve/main/split_files/diffusion_models/wan2.2_ti2v_5B_fp16.safetensors"},
	{wanFile{"upscale_models", "RealESRGAN_x2plus.safetensors", "89f045faba541d3dda3a6d5370d4ea6f588f8474cada0a1ee5d65397e669c2a9"}, "https://huggingface.co/kornia/real_esrgan/resolve/main/RealESRGAN_x2plus.safetensors"},
}

const (
	kleinModel = iota
	kleinText
	kleinVAE
	rife
	smallVAE
	smallWan
	esrgan
)

type reference struct {
	Role, Influence string
	Photo           []byte
	// Only a ComfyUI-confirmed generated filename may enter the graph.
	file string
}

var roles = map[string]string{
	"subject":     "subject identity, physical features, shapes and materials only. Ignore the background, framing and pose",
	"style":       "light, palette and photographic style only",
	"environment": "location and scenery only",
	"composition": "camera placement and framing only",
}

func validOptions(a storyRequest) bool {
	switch a.Engine {
	case "", "realvis", "klein", "exact":
	default:
		return false
	}
	switch a.Quality {
	case "", "draft", "cinematic", "ultra", "compact":
	default:
		return false
	}
	switch a.Grade {
	case "", "natural", "warm", "cool":
	default:
		return false
	}
	if len(a.References) > 6 || len(a.References) > 0 && a.Engine != "klein" || len(a.Photo) > 0 && a.Engine == "klein" {
		return false
	}
	if a.Action == "generate" && a.Engine == "exact" && len(a.Photo) == 0 {
		return false
	}
	for _, r := range a.References {
		if roles[r.Role] == "" || len(r.Photo) == 0 {
			return false
		}
		switch r.Influence {
		case "subtle", "balanced", "strong":
		default:
			return false
		}
	}
	return true
}
func modelsFor(a storyRequest) []wanFile {
	var models []wanFile
	add := func(ids ...int) {
		for _, i := range ids {
			models = append(models, studioModels[i].wanFile)
		}
	}
	if a.Action == "video" {
		if a.Quality == "compact" {
			models = append(models, wanFiles[1])
			add(smallWan, smallVAE)
		} else {
			models = append(models, wanFiles[1:]...)
			models = append(models, wan22Files[:2]...)
			if a.Quality == "" || a.Quality == "draft" {
				models = append(models, wan22Files[2:]...)
			}
			if a.Quality == "ultra" {
				add(esrgan, rife)
			}
		}
	} else if a.Engine == "klein" {
		add(kleinModel, kleinText, kleinVAE)
	} else if a.Engine != "exact" || a.Action == "revise" {
		models = append(models, photoModel)
	}
	return models
}
func exactGraph(file string) graph {
	g := graph{}
	image := g.add("5", "LoadImage", inputs{"image": file})
	g.add("31", "SaveImage", inputs{"images": image, "filename_prefix": "RenderLink/Story/" + random()[:16]})
	return g
}

// FLUX.2 conditions the denoiser on separate reference latents. Start with
// empty noise, so no source image dictates the new frame's composition.
func kleinGraph(prompt string, wide bool, refs []reference, opt photoOptions, seed uint32) graph {
	w, h := 768, 1344
	if wide {
		w, h = h, w
	}
	g := graph{}
	model := g.add("1", "UNETLoader", inputs{"unet_name": studioModels[kleinModel].name, "weight_dtype": "default"})
	clip := g.add("2", "CLIPLoader", inputs{"clip_name": studioModels[kleinText].name, "type": "flux2", "device": "default"})
	vae := g.add("3", "VAELoader", inputs{"vae_name": studioModels[kleinVAE].name})
	var text strings.Builder
	text.WriteString(prompt)
	if len(refs) > 0 {
		text.WriteString(". Create one new photograph. Follow the requested camera angle and scene. ")
		for i, r := range refs {
			fmt.Fprintf(&text, "Image %d (%s influence): use for %s. ", i+1, r.Influence, roles[r.Role])
		}
	}
	if opt.Creativity < 34 {
		text.WriteString(" Follow the description closely, retaining fine details.")
	} else if opt.Creativity > 66 {
		text.WriteString(" Explore a fresh composition and creative styling.")
	}
	if opt.Negative != "" {
		text.WriteString(" Avoid: " + opt.Negative)
	}
	pos := g.add("4", "CLIPTextEncode", inputs{"clip": clip, "text": text.String()})
	neg := g.add("5", "ConditioningZeroOut", inputs{"conditioning": pos})
	for i, r := range refs {
		k := strconv.Itoa(100 + i)
		img := g.add(k+"0", "LoadImage", inputs{"image": r.file})
		latent := g.add(k+"1", "VAEEncode", inputs{"pixels": img, "vae": vae})
		pos = g.add(k+"2", "ReferenceLatent", inputs{"conditioning": pos, "latent": latent})
		neg = g.add(k+"3", "ReferenceLatent", inputs{"conditioning": neg, "latent": latent})
	}
	guide := g.add("6", "CFGGuider", inputs{"model": model, "positive": pos, "negative": neg, "cfg": 1})
	noise := g.add("7", "RandomNoise", inputs{"noise_seed": seed})
	empty := g.add("8", "EmptyFlux2LatentImage", inputs{"width": w, "height": h, "batch_size": 1})
	sampler := g.add("9", "KSamplerSelect", inputs{"sampler_name": "euler"})
	sigmas := g.add("10", "Flux2Scheduler", inputs{"width": w, "height": h, "steps": 4})
	samples := g.add("11", "SamplerCustomAdvanced", inputs{"noise": noise, "guider": guide, "sampler": sampler, "sigmas": sigmas, "latent_image": empty})
	img := g.add("30", "VAEDecode", inputs{"samples": samples, "vae": vae})
	g.add("31", "SaveImage", inputs{"images": img, "filename_prefix": "RenderLink/Story/" + random()[:16]})
	return g
}

func finishVideo(g graph, pixels []any, fps int, wide bool, quality string) {
	if quality == "ultra" {
		up := g.add("40", "UpscaleModelLoader", inputs{"model_name": studioModels[esrgan].name})
		pixels = g.add("41", "ImageUpscaleWithModel", inputs{"upscale_model": up, "image": pixels})
		w, h := 1080, 1920
		if wide {
			w, h = h, w
		}
		pixels = g.add("42", "ImageScale", inputs{"image": pixels, "upscale_method": "lanczos", "width": w, "height": h, "crop": "center"})
		interp := g.add("43", "FrameInterpolationModelLoader", inputs{"model_name": studioModels[rife].name})
		pixels = g.add("44", "FrameInterpolate", inputs{"interp_model": interp, "images": pixels, "multiplier": 2})
		fps *= 2
	}
	v := g.add("32", "CreateVideo", inputs{"images": pixels, "fps": fps})
	g.add("31", "SaveVideo", inputs{"video": v, "filename_prefix": "RenderLink/Story/" + random()[:16], "format": "mp4", "codec": "h264"})
}
