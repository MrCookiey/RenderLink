#!/bin/sh
set -eu
export CGO_ENABLED=0 GOFLAGS=-buildvcs=false
go test .
go vet .
mkdir -p Windows Mac/RenderLink.app/Contents/MacOS
cp Info.plist Mac/RenderLink.app/Contents/
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o Windows/RenderLink.exe .
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o Mac/RenderLink.app/Contents/MacOS/RenderLink .
if [ "$(uname -s)" = Darwin ]; then
  xcrun swiftc -swift-version 5 -O -target arm64-apple-macos12.0 apple/StoryExport.swift -o Mac/RenderLink.app/Contents/MacOS/StoryExport
  codesign --force --sign - --timestamp=none Mac/RenderLink.app/Contents/MacOS/StoryExport
  codesign --force --sign - --timestamp=none Mac/RenderLink.app
  codesign --verify --strict --verbose=2 Mac/RenderLink.app
else
  echo "Mac output is for staging only. Sign and verify the complete app on macOS before packaging." >&2
fi
