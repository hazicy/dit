$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Set-Location "$PSScriptRoot/.."
New-Item -ItemType Directory -Force target/windows | Out-Null
$env:CGO_ENABLED = "1"
mise.exe exec -- go build -buildmode=c-shared -tags=with_gvisor -ldflags="-s -w -checklinkname=0" -o apps/windows/dit_ffi.dll ./bindings/ffi
dotnet build apps/windows/Dit.csproj -c Release -r win-x64
