$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Set-Location "$PSScriptRoot/.."
$env:CGO_ENABLED = '1'
$env:CC = "$(mise.exe which zig --tool zig@0.14.1) cc -target x86_64-windows-gnu"
New-Item -ItemType Directory -Force target/go | Out-Null
mise.exe exec -- go build -tags with_gvisor -o target/go/mihomo.exe github.com/metacubex/mihomo
$env:DIT_ENGINE = (Resolve-Path target/go/mihomo.exe).Path
mise.exe exec -- go test -count=1 -v ./...
mise.exe exec -- go vet ./...
