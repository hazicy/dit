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

## Runtime management

Open **设置 → 运行时管理** while the kernel is running. Windows uses the C ABI, Android uses gomobile, and Apple routes commands to the active Network Extension when the VPN is connected.

- Each profile starts with a fresh `dit.db`. Older `dit.sqlite3` files are left untouched. Subscription content, usage and refresh time are committed together.
- One sampler broadcasts per-second traffic updates to the dashboard and diagnostics views. Daily SQLite counters support date and month queries under **历史流量**, including while offline. Writes are batched every ten seconds and flushed on clean shutdown. History stores aggregate bytes and process, node and group names, without destination hosts.
- The global counters include short connections. Classification uses active connection deltas, so short connections and bytes between the last observation and close can be missed. A connection can appear in several nested groups. Process names depend on OS support.
- Node health uses Mihomo's recorded samples. Provider details depend on the subscription metadata returned by the server. Manual update failures are kept in memory.
- Rule buttons describe the next action. The kernel rejects actions from a previous configuration generation.
- DNS, FakeIP, sniffing, logging, TCP concurrency, unified delay and desktop TUN overrides are saved in SQLite and reapplied after subscription reloads and restarts. Unmodified fields inherit the active profile. Rule toggles are session-scoped. Editing DNS or sniffing reapplies the profile and can restart provider checks. System VPN sessions manage their own MTU and stack.
- GEOIP updates use the active DAT or MMDB format. Reload the profile after updating geographic databases.

## Desktop integration

Both clients save the TUN preference without activating a tunnel until connected. macOS uses its LaunchDaemon. Windows uses an embedded engine until the user installs the optional TUN service from Settings or first connects with TUN enabled.

### Windows service

- The UI keeps SQLite, subscriptions, settings, traffic accounting, proxy exceptions and the tray under the interactive account. The service hosts only the Mihomo engine. Initial installation can interrupt existing connections once. Later TUN switches call the live engine directly.
- Installation and removal require UAC consent from the same Windows administrator account. The installer registers an automatic LocalSystem service per owner SID under Program Files. The service accepts one local session on an owner-restricted named pipe. The client verifies the service PID with SCM. Closing the client stops the engine and leaves the service idle. Disconnecting keeps a warm engine for probes.
- The service rebuilds listener and TUN options. It ignores external controllers and custom provider cache paths, and accepts HTTP and inline providers. File providers require embedded mode. Uninstall from Settings while disconnected to return to embedded mode. Uninstall retains the protected runtime cache and user database.
- Build the service and DLL together. To update an installed service, uninstall it in Settings and install the version from the new client. Regenerate the typed JSON-RPC adapters with `go generate ./internal/kernel/remote` after changing `kernel.Kernel`.

Windows login startup uses the current user's Run key. System proxy bypass entries are merged with the original Windows exceptions. IPv4 CIDRs are converted to WinINet patterns. IPv6 addresses are supported individually. Proxy exceptions do not affect TUN routes.

Run `dotnet run --project tests/windows/ServiceChecks.csproj` to test the Windows service layer. On Windows, also check UAC cancellation, an active TUN switch, proxy restoration on exit and reopening the app from the tray.

## Native API

The Go services own runtime state, validation and persistence. WinUI, Compose and SwiftUI own the screens, labels and formatting. The Apple app sends the same typed requests to its VPN extension while connected.

Define runtime methods in `internal/bridge` and use explicit numeric wire IDs. Run `go generate ./internal/bridge` to regenerate the C#, Kotlin and Swift clients after changing methods or payloads. The generator test checks all three files. Rebuild the native libraries and the matching clients together.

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
