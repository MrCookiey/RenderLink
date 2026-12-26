# RenderLink 2.0.0-rc.12

[Anime Studio AI for Mac · Standalone Apple silicon edition and setup](SOLO.md)

Run ComfyUI on Windows 11 x64 and work from Apple Silicon over your trusted home network. Launch **RenderLink.exe** from the fully extracted Windows folder, then **RenderLink.app** on the Mac. Each desktop window starts its own Go engine. The interface uses WinForms with WebView2 on Windows and AppKit with WKWebView on macOS. No browser tab or hosted service is required. Open ComfyUI and local previews use secondary windows. Windows is unsigned. The Mac uses ad hoc signing without notarization.

Wait for renders to finish and quit any older version before updating. Keep your existing model folders and pairing settings. Windows may ask about the new RenderLinkCore.exe firewall identity. Use private networks only. Minimize the main window to keep the connection active. Closing it requests a safe shutdown. Only the optional model-link extension uses a browser receiver at http://127.0.0.1:18444/. Review suggested links in the app.

Start with [setup and troubleshooting](START-HERE.txt). The [Reels Factory source companion](integrations/ReelsFactory/README.txt) is optional.

## Storyboard on Mac

RC11 splits Storyboard into **Create → Review → Style & revise → Motion**. Use the top bar to switch pages and the RenderLink arrow to return to the workspace. Ember (orange) and Porcelain (white and blue) change the dashboard only. The desktop profile remembers the choice when local storage is available.

On Style & revise, select an unapproved frame. Compare a look, adjust the strength and click **Keep colour** to save a new PNG using the Mac and ComfyUI on Windows. The uploaded copy stays in ComfyUI/input. **Revise this image** runs a separate AI edit on the saved still. **Swap back** exchanges the two latest versions. Approve the result to use it in Motion. Reapproving adds it to the end of the shot order. A preview alone never changes the video input.

With the PC showing CUDA ONLINE, open **Storyboard** on the Mac. Write a scene description, generate four stills, revise individual images, and approve your choices in shot order. Enter a separate motion prompt to animate only the approved stills.

RC10 adds live progress under each generation button. An existing RC9 Windows server works with this Mac update. Each job listens for its own ComfyUI events using the paired connection. Elapsed time includes setup. Approximate percentages weight the processing stages. Time remaining covers estimated Windows rendering across the sequence, first from sampling speed and then from completed shots. Transfer and final export can add time. Without live events, completion checks continue. The video reaches 100% after the final MP4 is saved. Switching dashboard pages preserves progress.

For an older installation, update both apps. Keep existing ComfyUI models. Use a recent ComfyUI version with native FLUX.2 support. Review each model license and the proposed Windows folder before installing. The app verifies new downloads by SHA-256.

- **FLUX.2 Klein 4B FP8** starts with an empty canvas. Add up to six different views of your subject. Set each image to Subject, Style, Environment or Composition. Inputs keep the full frame at up to 768 pixels on the long side, rounded to multiples of 16. Influence and creativity are text instructions. Similarity, lighting and camera angles can vary. The model uses the avoidance list as instructions in the positive prompt.
- **RealVisXL** keeps RC8 single-photo image-to-image controls. **Animate my photo** copies the displayed center crop to one card for approval. A revision of that card uses RealVisXL. FLUX revisions use the selected still as a fresh reference. Save 2× PNG runs Lite2x on the Mac.
- The paired Windows PC retains the resized reference PNGs in ComfyUI/input. The Mac stores storyboard prompts and output filenames. Reselect photos after reloading. Optional Enhance on Mac sends only scene text to the on-device Apple Intelligence model on supported Macs with macOS 26 or later.

| Preset | Windows source | Export |
|---|---|---|
| Draft | Wan 14B, 480×832, 4 steps with LightX2V | 720p, 16 fps |
| Cinematic | Wan 14B, 720×1280, 20 steps | 720p, 16 fps |
| Compact | Wan 5B, 704×1280, 20 steps | 720p, 24 fps |
| Ultra | Cinematic plus Real-ESRGAN x2 and RIFE 4.26 on Windows | 1080p, 32 fps, 1–2 seconds per shot |

Landscape reverses the dimensions. Ultra upscales and interpolates within each shot. Test one short shot before a longer sequence, especially on 12 GB GPUs. The Mac can warm or cool each shot, then joins the silent clips in approval order under ~/Movies/RenderLink. Natural retains matching native clips without re-encoding. The machines have separate memory.

Model sources: [Klein](https://huggingface.co/black-forest-labs/FLUX.2-klein-4b-fp8), [text encoder](https://huggingface.co/Comfy-Org/Z-Image-Turbo), [VAE](https://huggingface.co/Comfy-Org/Flux-2-Dev), [Wan](https://huggingface.co/Comfy-Org/Wan-2.2), [Real-ESRGAN](https://huggingface.co/kornia/real_esrgan), [RIFE](https://huggingface.co/Comfy-Org/Frame-Interpolation), [RealVisXL](https://huggingface.co/SG161222/RealVisXL_V5.0).

- A packaged Mac build requires macOS, Go and the Swift compiler. Cross-compiling the Go binary alone leaves out StoryExport. Keep Windows outputs in place for revisions.

## What's included

- RC4 fixes dashboard restart in a reused browser tab and the short final frame duration in silent exports. Update both apps and use the new Reels Factory folder in the Mac ZIP.

- RC3 introduces sidebar navigation, a three-minute GPU and VRAM chart, a render studio with inline previews, and a matching Reels Factory workspace with clip and export playback.

- RC2 adds optional 2× neural upscaling and custom ONNX support to the Mac companion, a single-pass path for short silent projects, bounded audio padding and fewer dashboard requests. Run Export tools again before enabling AI upscale.

- Paired TLS 1.3 connection with pinned PC key, reusable connections and HTTP/WebSocket forwarding. Pairing changes persist before confirmation and close existing bridge streams.
- ComfyUI Portable installation with resume on retry and release digest verification. Up to two crash restarts per Windows app session for a managed process. No job replay.
- Dashboard with VRAM usage, API response time, NVIDIA telemetry when available, pending job removal, current job interruption, recent files and model inventory.
- Public Hugging Face safetensors downloads on the Windows host. A matching supplied hash and an available target path are required.
- Optional per-scene routing between Mac MLX and Windows ComfyUI, with a starter Wan graph, automatic clip transfer and local FFmpeg assembly.

## Reproduce

Use Go 1.26.5. On a Mac with Xcode installed, run `sh build.sh` to test, vet, compile and sign the universal Mac bundle. On Windows 11 x64 with .NET 8 SDK and WebView2 Evergreen Runtime, run `./desktop/build.ps1` in PowerShell to package the desktop client with its engine and runtime. Linux builds from build.sh contain only the engines. The release workflow extracts and launches both packaged apps with `--smoke` before publishing. For race checks on Linux with a C compiler, run `go test -race -cover .` separately.

For the simulated browser test use a disposable Linux environment, free loopback ports 8188, 8189 and 18443–18445, Python Playwright, FFmpeg and Chromium. Run `CHROMIUM=/path/to/chromium sh tests/browser.sh`. The harness uses loopback in place of a private PC address and simulated GPU responses.

Run `python3 -B integrations/ReelsFactory/test_route.py` with FFmpeg and ffprobe installed. A local stand-in returns synthetic clips. The test verifies routing decisions, graph substitution, transfer, concatenation, MP4 duration and cover creation.

## Validation boundary

Built and tested on Linux. Native launch, OS permissions, Windows extraction, live model transfers, NVIDIA metrics, MLX, real CUDA inference and Wi-Fi recovery still require hardware testing. Simulation results do not predict performance or establish that a particular workflow fits 12 GB of VRAM.
