# dit

Cross-platform proxy client with native UIs, a shared modular Go core, and the Mihomo kernel.

## Architecture

```text
dit/
├── apps/
│   ├── android/        # Kotlin + Jetpack Compose + VpnService
│   ├── apple/          # SwiftUI (iOS + macOS) + NEPacketTunnelProvider
│   └── windows/        # C# + WinUI 3 + System Proxy
├── bindings/
│   ├── mobile/         # gomobile (Android / iOS / macOS)
│   └── ffi/            # Cross-platform C ABI (Windows / Linux / macOS)
├── cmd/dit/            # CLI
├── internal/
│   ├── app/            # Unified application service & event dispatch
│   ├── model/          # Kernel-independent domain models
│   ├── subscription/   # URI, Base64, and Clash YAML subscription parser
│   ├── storage/        # SQLite persistence (nodes, subscriptions, settings)
│   ├── profile/        # Local profile file manager
│   ├── routing/        # Routing modes (global / rule / direct)
│   ├── kernel/         # Replaceable proxy kernel interface + mihomo adapter
│   └── diagnostics/    # Logging & TCP delay probing
└── scripts/            # Build & test scripts
```

## Development

- **Run Go tests & vet** (builds `mihomo.exe` automatically):
  ```powershell
  .\scripts\test.ps1
  ```
- **Build Windows client**:
  ```powershell
  .\apps\windows\build.ps1
  ```
- **Build Android client**:
  ```powershell
  .\scripts\android.ps1
  ```
- **Build Apple (iOS & macOS) on macOS**:
  ```bash
  ./scripts/apple.sh
  ```
