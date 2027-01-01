import SwiftUI

struct ConnectionsView: View {
    @Bindable var store: CoreStore
    @State private var searchText = ""
    @State private var isPaused = false
    @State private var tab = 0

    private var filtered: [Connection] {
        let q = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return store.connections }
        return store.connections.filter {
            $0.host.lowercased().contains(q)
                || $0.rule.lowercased().contains(q)
                || $0.chainSummary.lowercased().contains(q)
        }
    }

    var body: some View {
        Group {
            if tab == 1 {
                TrafficAnalyticsView(store: store)
            } else if filtered.isEmpty {
                ContentUnavailableView {
                    Label(searchText.isEmpty ? "暂无活跃连接" : "没有匹配连接", image: searchText.isEmpty ? "lucide-activity" : "lucide-search")
                } description: {
                    Text(searchText.isEmpty ? (store.isConnected ? "发起网络请求后将在此实时显示" : "连接代理后即可观测实时连接") : "尝试修改搜索关键词")
                }
            } else {
                List {
                    Section {
                        ForEach(filtered) { conn in
                            connectionRow(conn)
                        }
                    } header: {
                        Text("活跃连接（\(filtered.count)）")
                    }
                }
                .listStyle(.inset)
            }
        }
        .navigationTitle("连接")
        .searchable(text: $searchText, prompt: "搜索域名、规则或节点")
        .toolbar {
            ToolbarItem(placement: .principal) {
                Picker("", selection: $tab) {
                    Text("活跃连接").tag(0)
                    Text("流量统计").tag(1)
                }
                .pickerStyle(.segmented)
                .frame(maxWidth: 200)
            }
            ToolbarItemGroup {
                if tab == 0 {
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
        }
        .task(id: store.isMainWindowVisible) {
            guard store.isMainWindowVisible else { return }
            while !Task.isCancelled {
                if !isPaused && tab == 0 {
                    await store.reloadConnections()
                }
                try? await Task.sleep(for: .seconds(1))
            }
        }
    }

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
}
