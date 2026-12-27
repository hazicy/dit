$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
Set-Location "$PSScriptRoot/.."
$env:ANDROID_NDK_HOME = "$env:ANDROID_HOME/ndk/27.1.12297006"
$env:GOBIN = "$PWD/target/tools"
New-Item -ItemType Directory -Force $env:GOBIN,apps/android/app/libs | Out-Null
$env:Path = "$env:GOBIN;$env:Path"
mise.exe exec -- go install golang.org/x/mobile/cmd/gobind
mise.exe exec -- go tool gomobile bind "-target=android/arm64,android/amd64" -androidapi 28 "-tags=with_gvisor" -ldflags="-s -w -checklinkname=0 -extldflags=-Wl,-z,max-page-size=16384" -o apps/android/app/libs/dit.aar ./bindings/mobile
Set-Location apps/android
./gradlew.bat :app:assembleDebug
