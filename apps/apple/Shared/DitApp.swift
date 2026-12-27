import SwiftUI

@main
struct DitApp: App {
    @State private var store = CoreStore()

    var body: some Scene {
        WindowGroup {
            ContentView(store: store)
                .task { await store.bootstrap() }
        }
        #if os(macOS)
        .defaultSize(width: 820, height: 560)
        #endif
    }
}
