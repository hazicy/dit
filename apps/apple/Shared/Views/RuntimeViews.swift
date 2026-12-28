import SwiftUI

struct RuntimeSettingsSections: View {
    let store: CoreStore
    @State private var runtime: RtRuntime?
    @State private var status = ""
    @State private var busy = false
    @State private var testURL = ""
    @State private var dnsServers = ""
    @State private var dnsQuery = ""
    @State private var dnsResult = ""

    var body: some View {
        Group {
            if let r = runtime {
                Section("内核与性能") {
                    Toggle("TCP 并发", isOn: binding(r.tcp) { RtOverrides(tcp: $0) })
                    Toggle("统一延迟", isOn: binding(r.unified) { RtOverrides(unified: $0) })
                    Picker("日志等级", selection: Binding(
                        get: { r.log },
                        set: { apply(RtOverrides(log: $0), "日志等级已切换为 \($0)") }
                    )) {
                        ForEach(["debug", "info", "warning", "error", "silent"], id: \.self) { Text($0).tag($0) }
                    }
                    HStack {
                        TextField("测速地址", text: $testURL)
                            .textFieldStyle(.roundedBorder)
                        Button("保存") { apply(RtOverrides(testURL: testURL.trimmingCharacters(in: .whitespaces)), "测速地址已保存") }
                            .disabled(busy || testURL.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                }

                Section("DNS 与嗅探（\(r.dnsMode) · \(r.servers) 上游）") {
                    Toggle("内置 DNS", isOn: binding(r.dns) { RtOverrides(dns: $0) })
                    Toggle("DNS IPv6", isOn: binding(r.ipv6) { RtOverrides(ipv6: $0) })
                    Toggle("FakeIP 模式", isOn: binding(r.fake) { RtOverrides(fake: $0) })
                    Toggle("域名嗅探", isOn: binding(r.sniffer) { RtOverrides(sniffer: $0) })
                    Toggle("覆盖目标地址", isOn: binding(r.overrideDest) { RtOverrides(overrideDest: $0) })
                    HStack {
                        TextField("自定义上游 DNS（逗号分隔）", text: $dnsServers)
                            .textFieldStyle(.roundedBorder)
                        Button("替换") {
                            let list = dnsServers.split(separator: ",").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
                            if !list.isEmpty { apply(RtOverrides(servers: list), "上游 DNS 已更新") }
                        }
                        .disabled(busy)
                    }
                    HStack {
                        TextField("DNS 解析 / FakeIP 反查", text: $dnsQuery)
                            .textFieldStyle(.roundedBorder)
                            .onSubmit { runLookup() }
                        Button("查询") { runLookup() }
                            .disabled(busy || dnsQuery.trimmingCharacters(in: .whitespaces).isEmpty)
                    }
                    if !dnsResult.isEmpty {
                        Text(dnsResult)
                            .font(.caption.monospaced())
                            .textSelection(.enabled)
                    }
                }

                Section("维护与数据库") {
                    Button("清空 FakeIP 映射") { runAction("已清空 FakeIP 映射") { _ = try await store.apiClearFakeIP() } }
                    Button("释放内存") {
                        runAction("已触发内存回收") {
                            let mem = try await store.apiFreeMemory()
                            store.kernelMemory = Int64(mem)
                        }
                    }
                    Button("更新 GeoIP / MMDB") { runAction("GeoIP 已更新") { _ = try await store.apiUpdateGeoIP() } }
                    Button("更新 GeoSite") { runAction("GeoSite 已更新") { _ = try await store.apiUpdateGeoSite() } }
                }
                .disabled(busy)
            } else {
                Section("内核与性能") {
                    Text("连接代理或启动内核后可调整运行时参数与维护选项")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            if !status.isEmpty {
                Section {
                    Text(status)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
        }
        .task(id: store.isConnected) { await reload() }
    }

    private func binding(_ value: Bool, _ patch: @escaping (Bool) -> RtOverrides) -> Binding<Bool> {
        Binding(get: { value }, set: { apply(patch($0), "设置已保存") })
    }

    private func reload() async {
        if let r = try? await store.apiInspect() {
            runtime = r
            if testURL.isEmpty { testURL = r.testURL }
        } else {
            runtime = nil
        }
    }

    private func apply(_ patch: RtOverrides, _ okMsg: String) {
        guard !busy else { return }
        busy = true
        Task {
            defer { busy = false }
            do {
                let next = try await store.apiApply(patch)
                runtime = next
                testURL = next.testURL
                status = okMsg
            } catch {
                status = error.localizedDescription
            }
        }
    }

    private func runAction(_ okMsg: String, _ work: @escaping () async throws -> Void) {
        guard !busy else { return }
        busy = true
        Task {
            defer { busy = false }
            do {
                try await work()
                status = okMsg
            } catch {
                status = error.localizedDescription
            }
        }
    }

    private func runLookup() {
        let q = dnsQuery.trimmingCharacters(in: .whitespaces)
        guard !q.isEmpty else { return }
        dnsResult = "查询中…"
        Task {
            do {
                let isIP = q.allSatisfy { $0.isNumber || $0 == "." || $0 == ":" }
                if isIP {
                    dnsResult = try await store.apiReverse(q)
                } else {
                    let ans = try await store.apiResolve(q)
                    dnsResult = ans.map { "\($0.kind)  \($0.result) · \($0.millis) ms" }.joined(separator: "\n")
                }
            } catch {
                dnsResult = error.localizedDescription
            }
        }
    }
}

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
    @State private var mode = 0 // 0=live, 1=today, 2=month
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
                    Text("今日").tag(1)
                    Text("本月").tag(2)
                }
                .pickerStyle(.segmented)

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
        .task(id: mode) {
            if mode == 0 {
                summary = "等待实时流量采样…"
                while !Task.isCancelled {
                    do {
                        let live = try await store.apiLive()
                        summary = "实时速率  ↑ \(TrafficMonitor.formatBytes(Double(live.rates.uploadRate)))/s   ↓ \(TrafficMonitor.formatBytes(Double(live.rates.downloadRate)))/s"
                        entries = live.entries
                    } catch {
                        summary = error.localizedDescription
                        entries = []
                        return
                    }
                }
            } else {
                let fmt = DateFormatter()
                fmt.dateFormat = mode == 1 ? "yyyy-MM-dd" : "yyyy-MM"
                let period = fmt.string(from: Date())
                summary = "历史统计（\(period)）"
                do {
                    entries = try await store.apiHistory(period)
                } catch {
                    summary = error.localizedDescription
                    entries = []
                }
            }
        }
    }
}
