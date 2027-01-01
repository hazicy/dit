$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Set-Location "$PSScriptRoot/../.."
$env:CGO_ENABLED='1'
$env:CC="$(mise.exe which zig --tool zig@0.14.1) cc -target x86_64-windows-gnu"
New-Item -ItemType Directory -Force target/go | Out-Null
mise.exe exec -- go build -tags with_gvisor -ldflags="-s -w" -o target/go/dit-service.exe ./cmd/dit-service
mise.exe exec -- go build -tags with_gvisor -buildmode=c-shared -o target/go/dit_ffi.dll ./bindings/ffi
mise.exe exec -- go build -tags with_gvisor -o target/go/dit.exe ./cmd/dit
dotnet build apps/windows/Dit.csproj -c Debug
$out = Join-Path $PSScriptRoot 'bin/Debug/net8.0-windows10.0.19041.0/win-x64'
Write-Output "$out/Dit.exe"
