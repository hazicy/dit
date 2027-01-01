$ErrorActionPreference = 'Stop'
Set-Location "$PSScriptRoot/.."
New-Item -ItemType Directory -Force target/go | Out-Null
$env:CGO_ENABLED = '1'
$env:CC = "$(mise.exe which zig --tool zig@0.14.1) cc -target x86_64-windows-gnu"
mise.exe exec -- go build -tags with_gvisor -ldflags="-s -w -checklinkname=0" -o target/go/dit-service.exe ./cmd/dit-service
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
mise.exe exec -- go build -buildmode=c-shared -tags=with_gvisor -ldflags="-s -w -checklinkname=0" -o target/go/dit_ffi.dll ./bindings/ffi
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
dotnet build apps/windows/Dit.csproj -c Release -r win-x64
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
