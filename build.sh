#!/bin/sh
set -eu
export CGO_ENABLED=0 GOFLAGS=-buildvcs=false
go test .
go vet .
bin=Mac/RenderLink.app/Contents/MacOS
mkdir -p Windows "$bin"
cp Info.plist Mac/RenderLink.app/Contents/
if [ "$(uname -s)" != Darwin ]; then
  GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o Windows/RenderLinkCore.exe .
  GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$bin/RenderLinkCore" .
  echo "Only engines were built. Use macOS for the Mac desktop app and desktop/build.ps1 on Windows for the Windows desktop app." >&2
  exit 0
fi
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
for arch in arm64 x86_64; do
  goarch=arm64
  if [ "$arch" = x86_64 ]; then goarch=amd64; fi
  GOOS=darwin GOARCH=$goarch go build -trimpath -ldflags="-s -w" -o "$tmp/RenderLinkCore-$arch" .
  xcrun swiftc -swift-version 5 -O -target "$arch-apple-macos12.0" apple/Desktop.swift -o "$tmp/RenderLink-$arch"
  xcrun swiftc -swift-version 5 -O -target "$arch-apple-macos12.0" apple/StoryExport.swift -o "$tmp/StoryExport-$arch"
done
for tool in RenderLinkCore StoryExport RenderLink; do
  xcrun lipo -create "$tmp/$tool-arm64" "$tmp/$tool-x86_64" -output "$bin/$tool"
  xcrun lipo "$bin/$tool" -verify_arch arm64 x86_64
  codesign --force --sign - --timestamp=none "$bin/$tool"
done
codesign --force --sign - --timestamp=none Mac/RenderLink.app
codesign --verify --strict --verbose=2 Mac/RenderLink.app
