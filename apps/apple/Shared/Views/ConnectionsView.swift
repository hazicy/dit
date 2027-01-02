import SwiftUI

struct ConnectionsView: View {
    @Bindable var store: CoreStore
    @State private var searchText = ""
    @State private var isPaused = false
    #if os(macOS)
    @State private var selection: String?
    #endif

    private var trimmedQuery: String {
        searchText.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var filtered: [Connection] {
        let q = trimmedQuery.lowercased()
        guard !q.isEmpty else { return store.connections }
        return store.connections.filter {
            $0.host.lowercased().contains(q)
                || $0.rule.lowercased().contains(q)
                || $0.chainSummary.lowercased().contains(q)
        }
    }

    var body: some View {
        let connections = filtered
        Group {
            if connections.isEmpty {
                ContentUnavailableView {
                    Label(trimmedQuery.isEmpty ? "暂无活跃连接" : "没有匹配连接", image: trimmedQuery.isEmpty ? "lucide-activity" : "lucide-search")
                } description: {
                    Text(trimmedQuery.isEmpty ? (store.isConnected ? "发起网络请求后将在此实时显示" : "连接代理后即可观测实时连接") : "尝试修改搜索关键词")
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                #if os(macOS)
                connectionsTable(connections)
                #else
                List {
                    Section {
                        ForEach(connections) { conn in
                            connectionRow(conn)
                        }
                    } header: {
                        Text("活跃连接（\(connections.count)）")
                    }
                }
                .listStyle(.inset)
                #endif
            }
        }
        #if os(macOS)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            connectionSummary(connections)
        }
        #endif
        .navigationTitle("连接")
        .searchable(text: $searchText, prompt: "搜索连接")
        .toolbar {
            ToolbarItemGroup {
                Button {
                    isPaused.toggle()
                    if !isPaused {
                        Task { await store.reloadConnections() }
                    }
                } label: {
                    Text(isPaused ? "继续" : "暂停")
                }
                .help("暂停 / 恢复实时刷新")

                if !store.connections.isEmpty {
                    Button(role: .destructive) {
                        store.closeAllConnections()
                    } label: {
                        Label("断开全部", image: "lucide-trash-2")
                    }
                    .help("断开全部活跃连接")
                }
            }
        }
        .task(id: store.isMainWindowVisible) {
            guard store.isMainWindowVisible else { return }
            while !Task.isCancelled {
                if !isPaused {
                    await store.reloadConnections()
                }
                try? await Task.sleep(for: .seconds(1))
            }
        }
    }

    #if os(macOS)
    private func connectionsTable(_ connections: [Connection]) -> some View {
        Table(connections, selection: $selection) {
            TableColumn("主机") { conn in
                HStack(spacing: 6) {
                    Text(conn.network.uppercased())
                        .font(.caption2.monospaced().weight(.medium))
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1)
                        .background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 4))
                    Text(conn.host)
                        .font(.callout.monospaced())
                        .truncationMode(.middle)
                        .help(conn.host)
                }
            }
            .width(min: 180, ideal: 260)

            TableColumn("规则") { conn in
                Text(conn.rule.isEmpty ? "–" : conn.rule)
                    .foregroundStyle(conn.rule.isEmpty ? .tertiary : .secondary)
                    .truncationMode(.middle)
                    .help(conn.rule)
            }
            .width(min: 100, ideal: 150)

            TableColumn("链路") { conn in
                Text(conn.chainSummary.isEmpty ? "–" : conn.chainSummary)
                    .foregroundStyle(conn.chainSummary.isEmpty ? .tertiary : .primary)
                    .truncationMode(.middle)
                    .help(conn.chainSummary)
            }
            .width(min: 110, ideal: 160)

            TableColumn("下载") { conn in
                Text(TrafficMonitor.formatBytes(Double(conn.download)))
                    .monospacedDigit()
                    .frame(maxWidth: .infinity, alignment: .trailing)
            }
            .width(78)

            TableColumn("上传") { conn in
                Text(TrafficMonitor.formatBytes(Double(conn.upload)))
                    .monospacedDigit()
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, alignment: .trailing)
            }
            .width(78)

            TableColumn("") { conn in
                Button {
                    store.closeConnection(conn.id)
                } label: {
                    Image("lucide-x")
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.borderless)
                .help("断开此连接")
                .frame(maxWidth: .infinity, alignment: .center)
            }
            .width(28)
        }
        .contextMenu(forSelectionType: String.self) { ids in
            if let conn = connections.first(where: { ids.contains($0.id) }) {
                Button("复制主机") {
                    Clipboard.copy(conn.host)
                    store.showToast("已复制 \(conn.host)")
                }
                Button("断开连接", role: .destructive) {
                    store.closeConnection(conn.id)
                }
            }
        }
    }

    private func connectionSummary(_ connections: [Connection]) -> some View {
        let totalDownload = connections.reduce(Int64(0)) { $0 + $1.download }
        let totalUpload = connections.reduce(Int64(0)) { $0 + $1.upload }
        var parts: [String] = []
        if trimmedQuery.isEmpty {
            parts.append("共 \(connections.count) 个活跃连接")
        } else {
            parts.append("匹配 \(connections.count) / \(store.connections.count) 个连接")
        }
        if totalDownload > 0 || totalUpload > 0 {
            parts.append("↓ \(TrafficMonitor.formatBytes(Double(totalDownload)))  ↑ \(TrafficMonitor.formatBytes(Double(totalUpload)))")
        }
        if isPaused {
            parts.append("已暂停")
        }
        return Text(parts.joined(separator: " · "))
            .font(.caption.monospacedDigit())
            .foregroundStyle(.secondary)
            .frame(maxWidth: .infinity)
            .padding(.vertical, 6)
            .background(.bar)
    }
    #else
    private func connectionRow(_ conn: Connection) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 6) {
                    Text(conn.host)
                        .font(.body.weight(.medium))
                        .lineLimit(1)
                    Text(conn.network.uppercased())
                        .font(.caption2.weight(.medium))
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1)
                        .background(.quaternary.opacity(0.6), in: .rect(cornerRadius: 4))
                }

                HStack(spacing: 6) {
                    if !conn.chainSummary.isEmpty {
                        Text(conn.chainSummary)
                            .foregroundStyle(.tint)
                    }
                    if !conn.rule.isEmpty {
                        Text("· \(conn.rule)")
                            .foregroundStyle(.secondary)
                    }
                }
                .font(.caption)
                .lineLimit(1)
            }

            Spacer()

            VStack(alignment: .trailing, spacing: 2) {
                Text("↓ \(TrafficMonitor.formatBytes(Double(conn.download)))")
                    .font(.caption.monospacedDigit())
                Text("↑ \(TrafficMonitor.formatBytes(Double(conn.upload)))")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.secondary)
            }

            Button {
                store.closeConnection(conn.id)
            } label: {
                Image("lucide-x")
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.borderless)
            .help("断开此连接")
        }
        .padding(.vertical, 2)
    }
    #endif
}
