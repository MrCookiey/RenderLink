#!/bin/sh
set -eu
export CGO_ENABLED=0 GOFLAGS=-buildvcs=false
go test .
go vet .
mkdir -p Windows Mac/RenderLink.app/Contents/MacOS
cp Info.plist Mac/RenderLink.app/Contents/
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o Windows/RenderLinkCore.exe .
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o Mac/RenderLink.app/Contents/MacOS/RenderLinkCore .
if [ "$(uname -s)" = Darwin ]; then
  bin=Mac/RenderLink.app/Contents/MacOS
  xcrun swiftc -swift-version 5 -O -target arm64-apple-macos12.0 apple/Desktop.swift -o "$bin/RenderLink"
  codesign --force --sign - --timestamp=none "$bin/RenderLinkCore"
  xcrun swiftc -swift-version 5 -O -target arm64-apple-macos12.0 apple/StoryExport.swift -o Mac/RenderLink.app/Contents/MacOS/StoryExport
  codesign --force --sign - --timestamp=none Mac/RenderLink.app/Contents/MacOS/StoryExport
  codesign --force --sign - --timestamp=none Mac/RenderLink.app
  codesign --verify --strict --verbose=2 Mac/RenderLink.app
else
  echo "Only engines were built. Use macOS for the Mac desktop app and desktop/build.ps1 on Windows for the Windows desktop app." >&2
fi
