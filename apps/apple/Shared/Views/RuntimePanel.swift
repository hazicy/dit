import SwiftUI

enum RuntimeSection: String, CaseIterable, Identifiable {
    case settings = "运行配置", dns = "DNS 与嗅探", tun = "TUN", health = "节点健康"
    case providers = "提供者", rules = "规则与命中", live = "实时流量", history = "历史流量", geo = "地理数据库"
    var id: Self { self }
}

struct RuntimePanel: View {
    let store: CoreStore
    @Environment(\.dismiss) private var dismiss
    @State private var page: RuntimeSection
    @State private var config: RtRuntime?
    @State private var health: [RtHealth] = []
    @State private var providers: [RtProvider] = []
    @State private var rules: [RtRule] = []
    @State private var live: RtLiveTraffic?
    @State private var usage: [RtUsage] = []
    @State private var host = ""
    @State private var servers = ""
    @State private var mtu = ""
    @State private var date = Date()
    @State private var monthly = false
    @State private var notice = ""
    @State private var busy = false

    init(store: CoreStore, initial: RuntimeSection = .settings) {
        self.store = store
        _page = State(initialValue: initial)
    }

    var body: some View {
        NavigationStack {
            List {
                Picker("类别", selection: $page) {
                    ForEach(RuntimeSection.allCases) { p in Text(p.rawValue).tag(p) }
                }
                .pickerStyle(.menu)
                if busy { ProgressView() }
                if !notice.isEmpty { Text(notice).textSelection(.enabled) }
                switch page {
                case .settings, .dns, .tun:
                    if let config { settings(config) }
                case .providers: providerList
                case .health: healthList
                case .rules:
                    ForEach(rules, id: \.index) { rule in
                        Toggle(isOn: Binding(get: { !rule.disabled }, set: { enabled in
                            run {
                                _ = try await store.apiSetRule(.init(index: rule.index, generation: rule.generation, disabled: !enabled))
                                rules = try await store.apiRules()
                            }
                        })) {
                            Text("\(rule.type) \(rule.payload) → \(rule.proxy)")
                            Text("命中 \(rule.hits) / 未命中 \(rule.misses)").font(.caption)
                        }
                    }
                case .live:
                    if let live {
                        Text("↑ \(bytes(live.rates.uploadRate))/s   ↓ \(bytes(live.rates.downloadRate))/s")
                        totals(live.entries)
                    }
                case .history:
                    DatePicker("日期", selection: $date, displayedComponents: .date)
                    Toggle("按月汇总", isOn: $monthly)
                    Button("查询") { run { try await loadHistory() } }
                    Text("分类采样可能遗漏短连接，策略组统计可重叠。").font(.caption)
                    totals(usage)
                case .geo:
                    Section("更新后重新加载订阅以使用新数据") {
                        Button("更新 GEOIP / MMDB") { run { _ = try await store.apiUpdateGeoIP(); notice = "已更新" } }
                        Button("更新 GEOSITE") { run { _ = try await store.apiUpdateGeoSite(); notice = "已更新" } }
                    }
                }
            }
            .disabled(busy)
            .navigationTitle("运行时管理")
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("关闭") { dismiss() } }
            }
            .task(id: page) { await load() }
        }
        #if os(macOS)
        .frame(minWidth: 460, minHeight: 520)
        #endif
    }

    private func run(_ work: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        notice = ""
        Task {
            defer { busy = false }
            do { try await work() }
            catch { notice = error.localizedDescription }
        }
    }

    private func load() async {
        notice = ""
        busy = page != .live
        defer { if !Task.isCancelled { busy = false } }
        do {
            switch page {
            case .settings, .dns, .tun:
                config = try await store.apiInspect()
                mtu = String(config?.mtu ?? 0)
            case .health: health = try await store.apiHealth()
            case .providers: providers = try await store.apiProviders()
            case .rules: rules = try await store.apiRules()
            case .history: try await loadHistory()
            case .live:
                while !Task.isCancelled {
                    let next = try await store.apiLive()
                    try Task.checkCancellation()
                    live = next
                }
            case .geo: break
            }
        } catch {
            if !Task.isCancelled { notice = error.localizedDescription }
        }
    }

    private func loadHistory() async throws {
        let format = DateFormatter()
        format.locale = Locale(identifier: "en_US_POSIX")
        format.dateFormat = monthly ? "yyyy-MM" : "yyyy-MM-dd"
        usage = try await store.apiHistory(format.string(from: date))
    }

    private func setting<T>(_ value: T, _ patch: @escaping (T) -> RtOverrides) -> Binding<T> {
        Binding(get: { value }, set: { newValue in
            run { config = try await store.apiApply(patch(newValue)) }
        })
    }

    @ViewBuilder private func settings(_ r: RtRuntime) -> some View {
        if page == .settings {
            Text("\(r.mode) · Mixed \(r.mixedPort) · 修改自动保存")
            Toggle("TCP 并发", isOn: setting(r.tcp) { .init(tcp: $0) })
            Toggle("统一延迟", isOn: setting(r.unified) { .init(unified: $0) })
            Picker("日志等级", selection: setting(r.log) { .init(log: $0) }) {
                ForEach(["debug", "info", "warning", "error", "silent"], id: \.self) { Text($0) }
            }
        } else if page == .tun {
            Text("\(r.stack) · MTU \(r.mtu) · DNS \(r.hijack.joined(separator: ", "))")
            if r.vpn { Text("协议栈与 MTU 由系统 VPN 管理") }
            else {
                Picker("协议栈", selection: setting(r.stack) { .init(stack: $0) }) {
                    ForEach(["mixed", "system", "gvisor"], id: \.self) { Text($0) }
                }
                TextField("MTU 1280–65535", text: $mtu)
                Button("应用 MTU") {
                    guard let number = Int(mtu), (1280...65535).contains(number) else { notice = "MTU 范围 1280–65535"; return }
                    run { config = try await store.apiApply(.init(mtu: number)) }
                }
            }
        } else {
            Text("\(r.dnsMode) · \(r.servers) 个上游 · \(r.fakeRange)")
            TextField("域名或 FakeIP", text: $host)
            Button("解析 A / AAAA") {
                run {
                    notice = try await store.apiResolve(host).map { "\($0.kind) \($0.result) · \($0.millis) ms" }.joined(separator: "\n")
                }
            }
            Button("反查 FakeIP") { run { notice = try await store.apiReverse(host) } }
            Toggle("内置 DNS", isOn: setting(r.dns) { .init(dns: $0) })
            Toggle("DNS IPv6", isOn: setting(r.ipv6) { .init(ipv6: $0) })
            Toggle("FakeIP", isOn: setting(r.fake) { .init(fake: $0) })
            Toggle("域名嗅探", isOn: setting(r.sniffer) { .init(sniffer: $0) })
            Toggle("覆盖目标", isOn: setting(r.overrideDest) { .init(overrideDest: $0) })
            TextField("DNS 地址，逗号分隔", text: $servers)
            Button("替换上游") {
                let list = servers.components(separatedBy: ",").map { $0.trimmingCharacters(in: .whitespaces) }
                run { config = try await store.apiApply(.init(servers: list)); notice = "已保存" }
            }
            Button("清理 DNS 缓存") { run { _ = try await store.apiClearDNS(); notice = "已清理" } }
            Button("清理 FakeIP 映射") { run { _ = try await store.apiClearFakeIP(); notice = "已清理" } }
        }
    }

    @ViewBuilder private var providerList: some View {
        if !busy && providers.isEmpty { Text("没有外部提供者") }
        ForEach(providers.indices, id: \.self) { i in
            let p = providers[i]
            Section(p.name) {
                Text("\(p.kind) · \(p.vehicle) · \(p.count) 项")
                if let stamp = p.updatedAt, !stamp.hasPrefix("0001") { Text(stamp) }
                if let q = p.subscriptionInfo {
                    Text("已用 \(bytes(q.upload + q.download)) / \(q.total > 0 ? bytes(q.total) : "不限")")
                    if q.expire > 0 { Text(Date(timeIntervalSince1970: Double(q.expire)), style: .date) }
                }
                if let error = p.lastError { Text(error).foregroundStyle(.red) }
                if p.vehicle != "Inline" {
                    Button("更新") {
                        run {
                            _ = try await store.apiUpdateProvider(.init(kind: p.kind, name: p.name))
                            providers = try await store.apiProviders()
                            notice = "已更新"
                        }
                    }
                }
                if p.kind == "Proxy" {
                    Button("健康检查") { run { _ = try await store.apiCheckProvider(p.name); notice = "检查完成" } }
                }
            }
        }
    }

    private var healthList: some View {
        ForEach(health, id: \.name) { node in
            Section(node.name) {
                Text(node.samples.isEmpty ? "未测速" : node.alive ? "可用" : "不可用")
                ForEach(node.samples.indices, id: \.self) { i in
                    let p = node.samples[i]
                    LabeledContent(p.delay == 0 ? "失败" : "\(p.delay) ms") {
                        Text(Date(timeIntervalSince1970: Double(p.at)), style: .time)
                    }
                }
            }
        }
    }

    private func bytes(_ n: Int64) -> String { TrafficMonitor.formatBytes(Double(n)) }

    private func totals(_ items: [RtUsage]) -> some View {
        ForEach(items.indices, id: \.self) { i in
            let u = items[i]
            let label = ["total": "合计", "node": "节点", "group": "策略组", "process": "进程"][u.dimension] ?? u.dimension
            LabeledContent("\(label) \(u.name)", value: "↑ \(bytes(u.upload))   ↓ \(bytes(u.download))")
        }
    }
}
