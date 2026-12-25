$ErrorActionPreference = 'Stop'
$Root = Split-Path $PSScriptRoot
Set-Location $Root
$env:CGO_ENABLED = '0'
$env:GOFLAGS = '-buildvcs=false'
$Out = Join-Path $Root 'Windows/Desktop'
dotnet publish desktop/RenderLink.csproj -c Release -r win-x64 --self-contained true -o $Out
if ($LASTEXITCODE) { throw 'Desktop publish failed' }
go build -trimpath -ldflags='-s -w' -o "$Out/RenderLinkCore.exe" .
if ($LASTEXITCODE) { throw 'Windows engine build failed' }
Copy-Item START-HERE.txt, Go-LICENSE.txt $Out
Compress-Archive -Path "$Out/*" -DestinationPath RenderLink-Windows.zip -Force
