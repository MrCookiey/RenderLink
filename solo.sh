#!/bin/sh
# Build in a clean macOS checkout. Do not change the linked edition of the paired package.
set -eu
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
git archive HEAD | tar -xf - -C "$tmp"
out="$PWD/Anime-Studio-AI-Mac.zip"
src="$PWD/vendor-src"
test "$(git -C "$src" rev-parse HEAD)" = 908b255d84823bcd8449ce149bdd1ef3706a6490
cd "$tmp"
sed -i '' 's/-ldflags="-s -w"/-ldflags="-s -w -X main.edition=solo"/g' build.sh
sed -i '' 's/makeWindow(view, "RenderLink")/makeWindow(view, "Anime Studio AI")/;s/RenderLinkWorkspace/RenderLinkSoloWorkspace/' apple/Desktop.swift
sed -i '' "s/!!document.getElementById('mac')/!document.getElementById('soloPanel').hidden/" apple/Desktop.swift
sed -i '' 's/Hide RenderLink/Hide Anime Studio AI/g;s/Quit RenderLink/Quit Anime Studio AI/g;s/"RenderLink"/"Anime Studio AI"/g;s/RenderLink • Preview/Anime Studio AI • Preview/g;s/Reopen RenderLink/Reopen Anime Studio AI/g;s/earlier RenderLink/earlier Anime Studio AI/g;s/of RenderLink before/of Anime Studio AI before/g;s/The RenderLink window/The Anime Studio AI window/g;s/RenderLink-2x/Anime-Studio-AI-2x/g' apple/Desktop.swift
sh build.sh
app="Anime Studio AI.app"
mv Mac/RenderLink.app "$app"
bin="$app/Contents/MacOS"
res="$app/Contents/Resources"
plist="$app/Contents/Info.plist"
plutil -replace CFBundleVersion -string 215 "$plist"
plutil -replace CFBundleName -string "Anime Studio AI" "$plist"
plutil -replace CFBundleDisplayName -string "Anime Studio AI" "$plist"
plutil -replace CFBundleIdentifier -string local.renderlink.solo "$plist"
plutil -remove NSLocalNetworkUsageDescription "$plist"
plutil -replace LSMinimumSystemVersion -string 14.0 "$plist"
mkdir -p "$res"
cp Go-LICENSE.txt SOLO.md "$res/"
git -C "$src" archive --format=zip HEAD > "$res/ComfyUI.zip"
python3 -m pip download --no-deps --only-binary=:all: --platform macosx_11_0_arm64 --dest wheels uv==0.9.18
python3 - "$bin" "$res" <<'PY'
import sys,zipfile,pathlib
b,r=map(pathlib.Path,sys.argv[1:])
with zipfile.ZipFile(next(pathlib.Path('wheels').glob('uv*.whl'))) as z:
 for f in z.namelist():
  if f.endswith('/scripts/uv'): (b/'uv').write_bytes(z.read(f))
  if 'LICENSE' in f: (r/('uv-'+pathlib.Path(f).name)).write_bytes(z.read(f))
PY
chmod +x "$bin/uv"
xcrun lipo "$bin/uv" -verify_arch arm64
codesign --force --sign - --timestamp=none "$bin/uv"
codesign --force --sign - --timestamp=none "$app"
ditto -c -k --keepParent "$app" "$out"
ditto -x -k "$out" unpacked
codesign --verify --strict --deep "unpacked/$app"
"unpacked/$app/Contents/MacOS/RenderLink" --smoke
