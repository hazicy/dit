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

struct HealthSheetView: View {
    let store: CoreStore
    @Environment(\.dismiss) private var dismiss
    @State private var nodes: [RtHealth] = []
    @State private var error = ""

    var body: some View {
        NavigationStack {
            List {
                if !error.isEmpty {
                    Text(error).font(.caption).foregroundStyle(.red)
                }
                if nodes.isEmpty && error.isEmpty {
                    Text("暂无健康记录").foregroundStyle(.secondary)
                }
                ForEach(nodes, id: \.name) { n in
                    VStack(alignment: .leading, spacing: 4) {
                        HStack(spacing: 8) {
                            Circle()
                                .fill(n.samples.isEmpty ? Color.secondary : (n.alive ? Color.green : Color.red))
                                .frame(width: 8, height: 8)
                            Text(n.name).font(.body.weight(.medium))
                            Spacer()
                            Text(n.samples.isEmpty ? "未测速" : (n.alive ? "可用" : "不可用"))
                                .font(.caption)
                                .foregroundStyle(n.samples.isEmpty ? Color.secondary : (n.alive ? Color.green : Color.red))
                        }
                        if !n.samples.isEmpty {
                            Text(n.samples.map { h in
                                let t = Date(timeIntervalSince1970: TimeInterval(h.at)).formatted(date: .omitted, time: .standard)
                                return "\(t) \(h.delay > 0 ? "\(h.delay) ms" : "失败")"
                            }.joined(separator: "  "))
                            .font(.caption.monospacedDigit())
                            .foregroundStyle(.secondary)
                        }
                    }
                    .padding(.vertical, 2)
                }
            }
            .navigationTitle("节点健康历史")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("关闭") { dismiss() } }
            }
            .task {
                do {
                    nodes = try await store.apiHealth()
                } catch {
                    self.error = error.localizedDescription
                }
            }
        }
        #if os(macOS)
        .frame(minWidth: 460, minHeight: 400)
        #endif
    }
}

struct TrafficAnalyticsView: View {
    let store: CoreStore
    @State private var mode = 0
    @State private var date = Date()

    private var period: String {
        guard mode != 0 else { return "" }
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.calendar = Calendar(identifier: .gregorian)
        formatter.dateFormat = mode == 1 ? "yyyy-MM-dd" : "yyyy-MM"
        return formatter.string(from: date)
    }
    @State private var dimension = ""
    @State private var summary = "等待实时流量采样…"
    @State private var entries: [RtUsage] = []

    private var rows: [RtUsage] {
        let list = dimension.isEmpty ? entries : entries.filter { $0.dimension == dimension }
        return list.sorted { ($0.upload + $0.download) > ($1.upload + $1.download) }
    }

    var body: some View {
        let maxBytes = rows.map { $0.upload + $0.download }.max() ?? 0
        Form {
            Section {
                Picker("范围", selection: $mode) {
                    Text("实时").tag(0)
                    Text("按日").tag(1)
                    Text("按月").tag(2)
                }
                .pickerStyle(.segmented)

                if mode != 0 {
                    HStack {
                        DatePicker("日期", selection: $date, in: ...Date(), displayedComponents: .date)
                        Button(mode == 1 ? "今日" : "本月") { date = Date() }
                            .buttonStyle(.borderless)
                    }
                }

                Picker("维度", selection: $dimension) {
                    Text("全部").tag("")
                    Text("进程").tag("process")
                    Text("节点").tag("node")
                    Text("策略组").tag("group")
                }
                .pickerStyle(.segmented)

                Text(summary)
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.secondary)
            }

            Section("流量排行") {
                if rows.isEmpty {
                    Text("暂无流量记录").foregroundStyle(.secondary)
                } else {
                    ForEach(Array(rows.enumerated()), id: \.offset) { _, u in
                        let kind = switch u.dimension {
                        case "total": "合计"
                        case "node": "节点"
                        case "group": "策略组"
                        default: "进程"
                        }
                        let ratio = maxBytes > 0 ? min(1.0, Double(u.upload + u.download) / Double(maxBytes)) : 0
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(spacing: 8) {
                                Text(kind)
                                    .font(.caption2.weight(.medium))
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 2)
                                    .background(.quaternary, in: .rect(cornerRadius: 4))
                                Text(u.name.isEmpty ? "全部流量" : u.name)
                                    .lineLimit(1)
                                Spacer()
                                Text("↑ \(TrafficMonitor.formatBytes(Double(u.upload)))  ↓ \(TrafficMonitor.formatBytes(Double(u.download)))")
                                    .font(.caption.monospacedDigit())
                                    .foregroundStyle(.secondary)
                            }
                            ProgressView(value: ratio)
                        }
                        .padding(.vertical, 2)
                    }
                }
            }
        }
        .formStyle(.grouped)
        .task(id: "\(period)|\(store.isMainWindowVisible)") { [period] in
            if period.isEmpty {
                guard store.isMainWindowVisible else { return }
                entries = []
                summary = "等待实时流量采样…"
                while !Task.isCancelled {
                    do {
                        let live = try await store.apiLive()
                        guard !Task.isCancelled else { return }
                        summary = "实时速率  ↑ \(TrafficMonitor.formatBytes(Double(live.rates.uploadRate)))/s   ↓ \(TrafficMonitor.formatBytes(Double(live.rates.downloadRate)))/s"
                        entries = live.entries
                    } catch {
                        guard !Task.isCancelled else { return }
                        summary = error.localizedDescription
                        entries = []
                        return
                    }
                }
            } else {
                summary = "历史统计（\(period)）"
                do {
                    let history = try await store.apiHistory(period)
                    guard !Task.isCancelled else { return }
                    entries = history
                } catch {
                    guard !Task.isCancelled else { return }
                    summary = error.localizedDescription
                    entries = []
                }
            }
        }
    }
}
