#!/bin/sh
set -eu
export CGO_ENABLED=0 GOFLAGS=-buildvcs=false
go test .
go vet .
mkdir -p Windows Mac/RenderLink.app/Contents/MacOS
cp Info.plist Mac/RenderLink.app/Contents/
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o Windows/RenderLink.exe .
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o Mac/RenderLink.app/Contents/MacOS/RenderLink .
