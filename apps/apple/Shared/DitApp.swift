import SwiftUI

@main
struct DitApp: App {
    @State private var store = CoreStore()

    var body: some Scene {
        WindowGroup {
            MainView(store: store)
                .task { await store.bootstrap() }
                #if os(macOS)
                .onReceive(NotificationCenter.default.publisher(for: NSApplication.willTerminateNotification)) { _ in
                    store.cleanupOnTerminate()
                }
                #endif
        }
        #if os(macOS)
        .defaultSize(width: 900, height: 620)
        #endif

        #if os(macOS)
        MenuBarExtra {
            Text("dit · \(store.statusText)")
            Divider()
            Button(store.isConnected ? "断开连接" : "连接") {
                Task { await store.toggleConnection() }
            }
            .disabled(store.busy || (!store.isConnected && store.nodes.isEmpty))

            Picker("分流模式", selection: Binding(
                get: { store.routingMode },
                set: { store.setRoutingMode($0) }
            )) {
                ForEach(RoutingMode.allCases) { mode in
                    Text(mode.title).tag(mode)
                }
            }
            Divider()
            Button("退出 dit") {
                NSApplication.shared.terminate(nil)
            }
        } label: {
            Image(systemName: store.isConnected ? "bolt.shield.fill" : "bolt.shield")
        }
        #endif
    }
}
