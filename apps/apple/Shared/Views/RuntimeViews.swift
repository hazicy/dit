import SwiftUI

struct ProvidersSheetView: View {
    let store: CoreStore
    @Environment(\.dismiss) private var dismiss
    @State private var providers: [RtProvider] = []
    @State private var error = ""
    @State private var busy = false

    var body: some View {
        NavigationStack {
            List {
                if !error.isEmpty {
                    Text(error).font(.caption).foregroundStyle(.red)
                }
                if providers.isEmpty && error.isEmpty {
                    Text("暂无外部提供者").foregroundStyle(.secondary)
                }
                ForEach(providers, id: \.name) { p in
                    VStack(alignment: .leading, spacing: 6) {
                        Text(p.name).font(.headline)
                        Text("\(p.kind) · \(p.vehicle) · \(p.count) 项")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        if let err = p.lastError, !err.isEmpty {
                            Text(err).font(.caption).foregroundStyle(.red)
                        }
                        HStack(spacing: 10) {
                            if p.vehicle != "Inline" {
                                Button("更新") {
                                    Task {
                                        busy = true
                                        _ = try? await store.apiUpdateProvider(RtProviderRef(kind: p.kind, name: p.name))
                                        await reload()
                                        busy = false
                                    }
                                }
                                .buttonStyle(.bordered)
                                .disabled(busy)
                            }
                            if p.kind == "Proxy" {
                                Button("健康检查") {
                                    Task {
                                        busy = true
                                        _ = try? await store.apiCheckProvider(p.name)
                                        await reload()
                                        busy = false
                                    }
                                }
                                .buttonStyle(.bordered)
                                .disabled(busy)
                            }
                        }
                    }
                    .padding(.vertical, 4)
                }
            }
            .navigationTitle("外部提供者")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("关闭") { dismiss() } }
            }
            .task { await reload() }
        }
        #if os(macOS)
        .frame(minWidth: 440, minHeight: 380)
        #endif
    }

    private func reload() async {
        do {
            providers = try await store.apiProviders()
            error = ""
        } catch {
            self.error = error.localizedDescription
        }
    }
}
