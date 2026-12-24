Reels Factory Local • Apple Silicon source edition

Use the Apple Silicon version of Node.js 24 LTS from https://nodejs.org/
and Python 3.12 for macOS from https://www.python.org/downloads/macos/
or an existing uv installation for exports.

Extract the ZIP in Downloads. Open a new Terminal and run

cd "$HOME/Downloads/ReelsFactory" && npm ci && npm start

npm ci downloads the pinned dependencies including the Electron runtime.
Keep Terminal open. For later launches use

cd "$HOME/Downloads/ReelsFactory" && npm start

This is a development project. No app installation or changes to macOS
security settings are needed. If blocked, stop and share the error.
The previous .app and Install.command are not used.

Click Export tools and wait for Complete. Choose Import clips, add a
short video, select Portrait and HD, then click Export reel. Clips are
center cropped. Adding music replaces their original soundtrack.

WINDOWS AND AUTO MODES • RENDERLINK 2
Start both RenderLink apps and confirm CUDA ONLINE on Mac. Install Export
tools here. Windows mode does not need the Mac MLX engine. Auto needs MLX
and a usable local model cache for fallback. Existing imported clips always
stay on the Mac. The app and Python environment share the original location.

On Windows use a current ComfyUI with native CreateVideo and SaveVideo.
See https://comfyanonymous.github.io/ComfyUI_examples/wan/ for model links
and licensing. The included experimental Wan-Starter.json uses these files
directly in the following ComfyUI/models subfolders.

diffusion_models   wan2.1_t2v_1.3B_fp16.safetensors
text_encoders      umt5_xxl_fp8_e4m3fn_scaled.safetensors
vae                wan_2.1_vae.safetensors

Select Windows and choose Wan-Starter.json in this folder. Start with a
single short prompt, Portrait, Draft and 1 second. The starter uses 16 fps
with one extra frame. Duration can vary slightly. Check the Windows queue.
The Mac retrieves each completed clip and assembles Final.mp4 and Cover.jpg.
No model weights are included. Native GPU and Electron testing is pending.

Auto checks the queue and free VRAM before each scene. It uses Windows when
idle with enough reported memory. Otherwise it uses Mac MLX. The default
4 GiB threshold is a routing preference, not a model memory estimate.
Reference images or generated audio use Mac only. Different engines may
produce different visual styles. Local Cancel does not cancel PC work.
Check queue and history before resubmitting. A saved job number is in each
jobN.txt after submission. History reads retry for up to two hours.

For a custom graph, export ComfyUI API JSON with a positive {{prompt}}
marker. Optional numeric input markers are {{seed}}, {{width}}, {{height}},
{{seconds}}, {{frames}} (24 fps plus one) or {{frames16}} (16 fps plus one).
Save a video to output. The first supported MP4, WebM, MOV or MKV is used.
Use trusted local nodes. Offline mode only applies to Mac MLX downloads.
Remote graphs can access external services if configured to do so.

Optional AI setup. Click MLX engine after Export tools finishes. Review https://huggingface.co/prince-canuma/LTX-2.3-distilled and its upstream license and check free space before downloading weights. Allow tens of GB or more. Turn off cached-only mode for the first render, type one short scene and select 1 second and Draft. Approve downloads only if ready. Re-enable cached-only and retry after model caching. Cached-only sets Hugging Face and Transformers offline flags, not a system firewall. Keep the app open. The first generation may be slow, run out of memory or require model access. No cloud inference fallback.

Exports are in ~/Movies/Reels Factory. The Python environment and job
files use ~/AI/ReelsFactory/local-v01, shared with the prior build.
Prompts and intermediate files can remain on disk. Mac launch and MLX
generation are unverified. See LICENSE for source attribution.

RC2 • OPTIONAL AI UPSCALING
Run Export tools again to install NumPy and ONNX Runtime. Choose Import
clips or AI scenes, set the canvas, then select Lite 2× under AI upscale.
Start with a short low-resolution SDR clip. The model runs on the Mac CPU
after generation. The same process handles Windows-generated clips. HD is
selected automatically. The final video is center-cropped to the canvas,
encoded at 30 fps and resized to 1080 pixels on the short edge. The model
scale describes an intermediate frame. The source clip is never overwritten.

Lite 2× includes a small nonlinear subpixel model fitted to synthetic edges.
It has no temporal motion estimation and can introduce shimmer. Large inputs
may benefit more from leaving AI off. For a custom model, choose a trusted
local ONNX file with one RGB float32 NCHW input in [0,1] accepting 160x160
tiles and a first RGB output in [0,1] at 320x320 or 640x640. Inference uses
a 16-pixel overlap margin. The limits are 4.5 MP input and 18 MP enhanced
per frame. HDR and variable frame timings are not preserved. Silent exports
of up to eight clips without music or AI can use one encode without audio.
The Mac CPU path has no CUDA requirement. Live hardware testing is pending.

Developer tests from this directory require ffmpeg and ffprobe on PATH,
plus numpy, onnxruntime, onnx and coverage. Run
python3 -m coverage run --source=upscale,video_export -m unittest test_upscale test_route
python3 -m coverage report -m
The ONNX fixture checks the adapter and dimensions only. To reproduce
the bundled model run python3 train_lite.py in a disposable source copy.

RC3 • PREVIEW WORKSPACE
Use Local setup for tools and New reel for generation or import. Choose
a filename in Import clips to preview that source. Exports lists completed
reels and opens them in the preview pane. The newest completed export loads
after a successful render. For unsupported codecs use Open in default player
on an export or open the original source in Finder. A preview is not a live
view of frames being generated. Clear media resets the player and file list.
