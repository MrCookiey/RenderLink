# RenderLink Solo 2

Standalone desktop preview for Apple silicon, macOS 14 or later. Designed around a 64 GB M1 Max. Metal rendering still needs a hardware test.

## Studio

The Mac opens Create when Metal is ready. Choose a scene starter to load an editable prompt and four camera angles. The landscape illustrations are offline guides. Generated stills appear in My frames. Use Lens & lighting and Add move to write camera directions into the prompt. These are suggestions to the model and can be edited.

Local models checks filenames against the current ComfyUI inventory. Review missing files for each workflow before downloading. Installed means the file is listed, without a new checksum scan. New downloads are checked against pinned SHA-256 values. You can reuse the engine, board and models from Solo 1.

## Setup

1. Finish any jobs and quit paired RenderLink and other ComfyUI instances. Solo uses loopback ports 18444 and 8188.
2. Unzip RenderLink-Solo-Mac.zip and move RenderLink Solo.app to Applications. This test build is signed ad hoc and has no Apple notarization. If macOS reports damage, stop and check the archive against the release checksum.
3. Open **Local engine → Install & start**. Allow several GB for the private Python runtime and packages. Keep the app open. Later launches reuse the installation.
4. Wait for **Metal online**. In Storyboard, try **Animate my photo** for a first test. Prepare a photo, approve it, describe the movement and choose one second. For four new images use FLUX.2 Klein with optional separate references or RealVisXL for restyling.
5. When prompted, choose **Review missing models → Download on Mac**. Review licenses and disk space. Return to Storyboard and retry when downloads finish. Plan for about 50 GB free if using all three engines, plus space for outputs. Downloads require internet. Standard generation runs locally, with CPU fallback for some operations. Wan 2.2 5B uses 24 fps, one or two seconds per shot. Allow extra time for the first render.

Finished videos go to `~/Movies/RenderLink Solo`. In Finder press Command-Shift-G to visit `~/Library/Application Support/RenderLink Solo` for engine.log, ComfyUI/models, ComfyUI/input and ComfyUI/output. The paired edition has its own settings and models. Solo starts no pairing or LAN service. Local apps can access the ComfyUI loopback API.

## Build

Use a clean macOS checkout with Xcode, Go from go.mod, and Python 3 with pip. Checkout Comfy-Org/ComfyUI commit 908b255d84823bcd8449ce149bdd1ef3706a6490 under vendor-src and run `sh solo.sh`. The script builds committed HEAD. The app contains ComfyUI source with its license in Resources/ComfyUI.zip and uv 0.9.18 with its licenses. Python packages are resolved at installation. CI checks the extracted desktop shell on Intel. The installer requires an arm64 process.
