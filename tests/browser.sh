#!/bin/sh
set -eu
d=$(mktemp -d)
cp integrations/ReelsFactory/*.py integrations/ReelsFactory/Wan-Starter.json "$d/"
cp *.go ui.html go.mod tests/check.py "$d/"
cd "$d"
mkdir sim temp
cp main.go lifecycle.go studio.go install.go reconnect.go download.go hide_*.go ui.html sim/
sed -i 's/18444/18445/g;s/8188/8189/g' sim/main.go
sed -i 's@"https://" + p.IP + ":18443"@"https://127.0.0.1:18443"@g' sim/main.go
go build -buildvcs=false -o macsim ./sim
go test -buildvcs=false -c -o demo
DEMO=1 ./demo -test.run TestDemo & pid=$!
XDG_CONFIG_HOME=$PWD/temp ./macsim >mac.url & mpid=$!
trap 'kill "$pid" "$mpid" 2>/dev/null || true; rm -rf "$d"' EXIT
sleep .6
python3 check.py
