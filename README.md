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

## Profiles

Choose **订阅 → 生效配置档案** to activate a profile. Importing a subscription
creates a default profile with its own stable ID, independent of the source.
A Clash YAML profile uses its own groups, rules and configuration; a standalone
node subscription uses only that subscription's nodes. Native clients read a
typed profile snapshot and tag selection requests with its revision. The previous automatic
selection behavior remains available as **自动（兼容）** and is the default for
existing installations. Selected profiles and their node/group choices survive
restarts. Offline switches validate the prepared configuration; a live switch
only commits the active profile and new revision after successful kernel reload.
A failed switch keeps the previous selection. HTTP proxy- and rule-provider
caches are namespaced by profile ID; existing local file providers are left intact.
Switch away from an active profile before deleting its subscription. Inactive
subscription updates do not reload the selected profile. Device-wide runtime
overrides, listener and VPN settings remain shared; this does not duplicate them
per profile.

## Runtime management

Open **设置 → 运行时管理** while the kernel is running. Windows uses the C ABI, Android uses gomobile, and Apple routes commands to the active Network Extension when the VPN is connected.

- One sampler broadcasts per-second traffic updates to the dashboard and diagnostics views. Daily SQLite counters support date and month queries under **历史流量**, including while offline. Writes are batched every ten seconds and flushed on clean shutdown. History stores aggregate bytes and process, node and group names, without destination hosts.
- The global counters include short connections. Classification uses active connection deltas, so short connections and bytes between the last observation and close can be missed. A connection can appear in several nested groups. Process names depend on OS support.
- Node health uses Mihomo's recorded samples. Provider details depend on the subscription metadata returned by the server. Manual update failures are kept in memory.
- Rule buttons describe the next action. The kernel rejects actions from a previous configuration generation.
- DNS, FakeIP, sniffing, logging, TCP concurrency, unified delay and desktop TUN overrides are saved in SQLite and reapplied after subscription reloads and restarts. Unmodified fields inherit the active profile. Rule toggles are session-scoped. Editing DNS or sniffing reapplies the profile and can restart provider checks. System VPN sessions manage their own MTU and stack.
- GEOIP updates use the active DAT or MMDB format. Reload the profile after updating geographic databases.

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
