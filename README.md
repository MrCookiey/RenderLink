# RenderLink

Control a Windows NVIDIA ComfyUI server from an Apple Silicon Mac over a trusted home network.

**1.0 beta** · Windows 11 x64 · macOS ARM64

## Quick start

1. Launch RenderLink.exe on Windows. Allow private network access. Use **Install & start** or select an existing ComfyUI Portable folder.
2. Wait for **CUDA ONLINE**, choose the PC's private IPv4 address and save the pairing file.
3. Transfer the file privately to the Mac. Open RenderLink.app, import the file and click **Open ComfyUI**. Delete the exported copies.
4. Choose a local workflow and install its models on Windows. Keep both apps running.

[Setup, troubleshooting and removal](START-HERE.txt)

## How it works

The Mac forwards local ComfyUI requests and WebSocket traffic from port 8188 to the Windows server on port 18443 using TLS 1.3, a pinned public key and a random credential. Each dashboard runs on loopback port 18444. CUDA runs on Windows. The bridge requires a ComfyUI-compatible client.

Treat pairing files as passwords. They grant full ComfyUI API access. Keep the ports off the public internet. Revoke lost credentials on the PC and quit both apps to close active sessions.

## Build and test

From a POSIX shell with Go 1.26.5 installed, run `sh build.sh`. The script runs tests, checks the source with go vet and builds Windows/RenderLink.exe and Mac/RenderLink.app. No external Go dependencies are required.

Tests use a simulated GPU service. Native installation, GPU performance and OS firewall behavior still need hardware validation. Builds have no verified publisher signature or Apple notarization.
