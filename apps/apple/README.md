# dit Apple (iOS & macOS)

Shared SwiftUI app + `NEPacketTunnelProvider` Network Extension backed by `bindings/mobile` (`mihomo` embedded kernel).

## Build (on macOS)

1. Generate `Mobile.xcframework` and the Xcode project:
   ```bash
   ./scripts/apple.sh
   ```
2. Open `apps/apple/Dit.xcodeproj` in Xcode, set your Development Team on both `Dit` and `TunnelExtension`, and run on iOS or macOS.
