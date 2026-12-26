#!/bin/sh
set -eu
d=$(mktemp -d)
cp integrations/ReelsFactory/*.py integrations/ReelsFactory/Wan-Starter.json "$d/"
cp *.go ui.html solo.html anime.html anime.b64 go.mod tests/check.py "$d/"
mkdir -p "$d/integrations/ReelsFactory"
cp integrations/ReelsFactory/Lite2x.json "$d/integrations/ReelsFactory/"
cd "$d"
mkdir sim temp
cp -R integrations sim/
cp story*.go routing.go main.go lifecycle.go studio.go install.go reconnect.go download.go hide_*.go ui.html solo.html anime.html anime.b64 sim/
sed -i 's/18444/18445/g;s/8188/8189/g' sim/main.go
sed -i 's@"https://" + p.IP + ":18443"@"https://127.0.0.1:18443"@g' sim/main.go sim/story.go
go build -buildvcs=false -o macsim ./sim
go test -buildvcs=false -c -o demo
DEMO=1 ./demo -test.run TestDemo & pid=$!
trap 'kill "$pid" 2>/dev/null || true; rm -rf "$d"' EXIT
sleep .6
python3 check.py
