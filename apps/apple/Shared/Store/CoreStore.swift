import Foundation
@preconcurrency import NetworkExtension
import Observation
@preconcurrency import Mobile
#if os(macOS)
import ServiceManagement
#endif

@MainActor
@Observable
final class CoreStore {
    static let appGroup = "group.app.dit.client"
    static let tunnelBundleID = "app.dit.client.tunnel"
    nonisolated static let listenPort = 2080

    var selectedTab: NavTab = .dashboard
    var nodes: [Node] = []
    var groups: [ProxyGroup] = []
    var connections: [Connection] = []
    var subscriptionDetails: [String: SubscriptionDetail] = [:]
    var logs: [LogEntry] = []
    var rules: [RuleItem] = []
    var kernelMemory: Int64 = 0
    var selectedNodeID: Int64? {
        didSet {
            if let id = selectedNodeID { try? client?.setSelectedNode(id) }
        }
    }
    var routingMode: RoutingMode = .rule
    var mixedPort: Int = listenPort
    var allowLAN: Bool = false
    var autoUpdateHours: Int = 0
    var launchAtLogin: Bool = false
    var tunEnabled: Bool = false
    #if os(macOS)
    var systemProxyEnabled: Bool = true
    #else
    var systemProxyEnabled: Bool = false
    #endif
    var localRunning: Bool = false
    var localConnecting: Bool = false
    var delays: [Int64: Int64] = [:]
    var testingGroups: Set<String> = []
    var isTestingAll: Bool = false
    var vpnStatus: NEVPNStatus = .disconnected
    var errorMessage: String?
    var toastMessage: String?
    var busy = false

    let traffic = TrafficMonitor()

    private var client: MobileClient?
    private var manager: NETunnelProviderManager?
    private var statusObserver: NSObjectProtocol?
    private var trafficTask: Task<Void, Never>?
    private var toastTask: Task<Void, Never>?

    var mixedProxyAddress: String { "http://127.0.0.1:\(mixedPort)" }

    var isConnected: Bool { vpnStatus == .connected || localRunning }
    var isTransitioning: Bool {
        localConnecting || vpnStatus == .connecting || vpnStatus == .disconnecting || vpnStatus == .reasserting
    }

    var statusText: String {
        if localConnecting { return "正在连接…" }
        if localRunning { return "已连接" }
        switch vpnStatus {
        case .connected: return "已连接"
        case .connecting: return "正在连接…"
        case .disconnecting: return "正在断开…"
        case .reasserting: return "正在重连…"
        default: return "未连接"
        }
    }

    var connectionHint: String {
        if isConnected {
            return "已运行 \(traffic.duration) · 累计 \(traffic.totalTraffic)"
        }
        if nodes.isEmpty {
            return "请先在「订阅」页添加订阅"
        }
        return "共 \(nodes.count) 个节点 · \(routingMode.title)模式"
    }

    var subscriptions: [String] {
        Array(Set(nodes.map(\.subscription))).sorted()
    }

    func nodeCount(for subscription: String) -> Int {
        nodes.filter { $0.subscription == subscription }.count
    }

    func node(named name: String) -> Node? {
        nodes.first { $0.name == name }
    }

    func delay(forProxy name: String, in group: ProxyGroup) -> Int64? {
        if let id = node(named: name)?.id, let ms = delays[id] {
            return ms
        }
        return group.memberDelays?[name]
    }

    func showToast(_ message: String) {
        toastTask?.cancel()
        toastMessage = message
        toastTask = Task {
            try? await Task.sleep(for: .seconds(2))
            if !Task.isCancelled { toastMessage = nil }
        }
    }

    func bootstrap() async {
        do {
            let root = Self.sharedContainerURL().path
            var err: NSError?
            client = MobileOpen(root, &err)
            if let err { throw err }
            if let raw = client?.routingMode(), let mode = RoutingMode(rawValue: raw) {
                routingMode = mode
            }
            if let hours = client?.autoUpdateHours() {
                autoUpdateHours = Int(hours)
            }
            if let port = client?.mixedPort(), port > 0 {
                mixedPort = Int(port)
            }
            #if os(macOS)
            launchAtLogin = SMAppService.mainApp.status == .enabled
            #endif
            if let saved = client?.selectedNode(), saved > 0 {
                selectedNodeID = saved
            }
            try reloadNodes()
            try? await loadTunnelManager()
            #if os(macOS)
            if !nodes.isEmpty, let client = self.client {
                Task { [weak self] in
                    await Task.detached(priority: .utility) {
                        try? client.startCore()
                    }.value
                    self?.reloadGroups()
                }
            }
            #endif
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func reloadNodes() throws {
        guard let client else { return }
        let list = try client.listNodes()
        nodes = (0..<list.len()).compactMap { i in
            guard let item = list.get(i) else { return nil }
            return Node(id: item.id_, name: item.name, subscription: item.subscription, protocolName: item.protocol)
        }
        if selectedNodeID == nil || !nodes.contains(where: { $0.id == selectedNodeID }) {
            selectedNodeID = nodes.first?.id
        }
        reloadGroups()
        reloadSubscriptionDetails()
    }

    func reloadSubscriptionDetails() {
        guard let client else { return }
        var err: NSError?
        let json = client.subscriptionDetailsJSON(&err)
        if err == nil,
           let data = json.data(using: .utf8),
           let decoded = try? JSONDecoder().decode([String: SubscriptionDetail].self, from: data) {
            subscriptionDetails = decoded
        }
    }

    func reloadLogs() {
        guard let client else { return }
        var err: NSError?
        let json = client.logsJSON(&err)
        if err == nil,
           let data = json.data(using: .utf8),
           let decoded = try? JSONDecoder().decode([LogEntry].self, from: data) {
            logs = decoded.reversed()
        }
    }

    func reloadGroups() {
        guard let client else { return }
        var err: NSError?
        let json = client.groupsJSON(&err)
        if err == nil,
           let data = json.data(using: .utf8),
           let decoded = try? JSONDecoder().decode([ProxyGroup].self, from: data) {
            groups = decoded
        }
    }

    func reloadConnections() async {
        guard let client else { return }
        let decoded: [Connection]? = await Task.detached(priority: .utility) {
            var err: NSError?
            let json = client.connectionsJSON(&err)
            guard err == nil, let data = json.data(using: .utf8) else { return nil }
            return try? JSONDecoder().decode([Connection].self, from: data).sorted { $0.start > $1.start }
        }.value
        if let decoded {
            connections = decoded
        }
    }

    func closeConnection(_ id: String) {
        try? client?.closeConnection(id)
        Task { await reloadConnections() }
    }

    func closeAllConnections() {
        try? client?.closeAllConnections()
        Task { await reloadConnections() }
        showToast("已断开全部连接")
    }

    func selectGroupProxy(_ group: String, name: String) {
        do {
            try client?.selectGroupProxy(group, name: name)
            reloadGroups()
            showToast("已切换 \(group) → \(name)")
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func unfixGroupProxy(_ group: String) {
        do {
            try client?.unfixGroupProxy(group)
            reloadGroups()
            showToast("已恢复 \(group) 自动选择")
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func addFeed(id: String, input: String) async -> Bool {
        var succeeded = false
        await perform {
            guard let client = self.client else { return }
            let trimmed = input.trimmingCharacters(in: .whitespacesAndNewlines)
            let lower = trimmed.lowercased()
            if lower.hasPrefix("https://") || lower.hasPrefix("http://") {
                try client.subscribe(id, url: trimmed)
            } else {
                try client.add(id, body: trimmed)
            }
            try self.reloadNodes()
            succeeded = true
            self.showToast("已添加订阅「\(id)」")
        }
        return succeeded
    }

    func refreshFeed(_ id: String) async {
        await perform {
            try self.client?.refresh(id)
            try self.reloadNodes()
            self.showToast("已更新「\(id)」")
        }
    }

    func refreshAllFeeds() async {
        let ids = subscriptions
        guard !ids.isEmpty else { return }
        await perform {
            for id in ids {
                try self.client?.refresh(id)
            }
            try self.reloadNodes()
            self.showToast("已更新全部 \(ids.count) 个订阅")
        }
    }

    func removeFeed(_ id: String) async {
        await perform {
            try self.client?.remove(id)
            try self.reloadNodes()
            self.showToast("已删除「\(id)」")
        }
    }

    func setRoutingMode(_ mode: RoutingMode) {
        do {
            try client?.setRoutingMode(mode.rawValue)
            routingMode = mode
            reloadGroups()
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func setAutoUpdateHours(_ hours: Int) {
        do {
            try client?.setAutoUpdateHours(Int32(hours))
            autoUpdateHours = hours
            showToast(hours > 0 ? "已开启每 \(hours) 小时自动更新订阅" : "已关闭订阅自动更新")
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func setLaunchAtLogin(_ enabled: Bool) {
        #if os(macOS)
        do {
            if enabled {
                try SMAppService.mainApp.register()
            } else {
                try SMAppService.mainApp.unregister()
            }
            launchAtLogin = SMAppService.mainApp.status == .enabled
            showToast(launchAtLogin ? "已开启开机自启" : "已关闭开机自启")
        } catch {
            launchAtLogin = SMAppService.mainApp.status == .enabled
            errorMessage = error.localizedDescription
        }
        #endif
    }

    func testAllDelays() async {
        guard let client, !isTestingAll else { return }
        isTestingAll = true
        defer { isTestingAll = false }
        let json: String = await Task.detached {
            var err: NSError?
            let res = client.testAllDelaysJSON(&err)
            return err == nil ? res : "{}"
        }.value
        if let data = json.data(using: .utf8),
           let raw = try? JSONSerialization.jsonObject(with: data) as? [String: NSNumber] {
            var next = delays
            for (k, v) in raw {
                if let id = Int64(k) { next[id] = v.int64Value }
            }
            delays = next
        }
        reloadGroups()
        showToast("全部节点测速完成")
    }

    func testGroupDelays(_ group: ProxyGroup) async {
        guard let client, !testingGroups.contains(group.name) else { return }
        testingGroups.insert(group.name)
        defer { testingGroups.remove(group.name) }

        let groupName = group.name
        let json: String = await Task.detached {
            var err: NSError?
            let res = client.testGroupDelayJSON(groupName, error: &err)
            return err == nil ? res : "{}"
        }.value
        if let data = json.data(using: .utf8),
           let raw = try? JSONSerialization.jsonObject(with: data) as? [String: NSNumber] {
            var next = delays
            for (name, v) in raw {
                if let id = node(named: name)?.id { next[id] = v.int64Value }
            }
            delays = next
        }
        reloadGroups()
    }

    func testDelay(for nodeID: Int64) async {
        guard let client else { return }
        let ms: Int64 = await Task.detached {
            var val: Int64 = -1
            try? client.testDelay(nodeID, ret0_: &val)
            return val
        }.value
        delays[nodeID] = ms
    }

    func setMixedPort(_ port: Int) {
        do {
            try client?.setMixedPort(Int32(port))
            mixedPort = port
            #if os(macOS)
            if isConnected && systemProxyEnabled {
                Task { try? await SystemProxyService.apply(enabled: true, port: port) }
            }
            #endif
            showToast("混合监听端口已更新为 \(port)")
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func setSystemProxy(_ enabled: Bool) {
        #if os(macOS)
        guard enabled != systemProxyEnabled else { return }
        systemProxyEnabled = enabled
        guard isConnected else {
            showToast(enabled ? "连接后将自动开启系统代理" : "已关闭系统代理")
            return
        }
        let port = mixedPort
        Task {
            do {
                try await SystemProxyService.apply(enabled: enabled, port: port)
                showToast(enabled ? "已开启系统代理" : "已关闭系统代理")
            } catch {
                systemProxyEnabled = !enabled
                errorMessage = error.localizedDescription
            }
        }
        #else
        systemProxyEnabled = enabled
        #endif
    }

    func cleanupOnTerminate() {
        if localRunning {
            client?.stop()
            localRunning = false
        }
        #if os(macOS)
        if systemProxyEnabled {
            SystemProxyService.clearSync()
            systemProxyEnabled = false
        }
        #endif
    }

    func toggleConnection() async {
        await perform {
            if self.localRunning {
                #if os(macOS)
                if self.systemProxyEnabled {
                    try? await SystemProxyService.apply(enabled: false)
                }
                #endif
                try? self.client?.pause()
                self.localRunning = false
                self.stopTrafficPolling()
                return
            }
            if self.vpnStatus == .connected || self.isTransitioning {
                self.manager?.connection.stopVPNTunnel()
                return
            }
            guard !self.nodes.isEmpty else { return }

            #if os(macOS)
            if !self.tunEnabled {
                guard let client = self.client else { return }
                let nodeID = self.selectedNodeID ?? 0
                self.localConnecting = true
                defer { self.localConnecting = false }
                try await Task.detached {
                    try client.start(-1, node: nodeID)
                }.value
                if self.systemProxyEnabled {
                    try await SystemProxyService.apply(enabled: true, port: self.mixedPort)
                }
                self.localRunning = true
                self.traffic.reset()
                self.startTrafficPolling()
                self.reloadGroups()
                return
            }
            #endif

            guard let manager = self.manager else {
                throw NSError(domain: "Dit", code: 1, userInfo: [
                    NSLocalizedDescriptionKey: "未配置 Network Extension 签名，请在 Xcode 中设置 Development Team 后运行，或关闭 TUN 模式使用系统代理"
                ])
            }
            try manager.connection.startVPNTunnel(options: [
                "nodeID": NSNumber(value: self.selectedNodeID ?? 0)
            ])
        }
    }

    private func loadTunnelManager() async throws {
        let managers = try await NETunnelProviderManager.loadAllFromPreferences()
        let mgr = managers.first ?? NETunnelProviderManager()
        let proto = (mgr.protocolConfiguration as? NETunnelProviderProtocol) ?? NETunnelProviderProtocol()
        proto.providerBundleIdentifier = Self.tunnelBundleID
        proto.serverAddress = "dit"
        mgr.protocolConfiguration = proto
        mgr.localizedDescription = "dit"
        mgr.isEnabled = true
        try await mgr.saveToPreferences()
        try await mgr.loadFromPreferences()

        manager = mgr
        updateVPNStatus(mgr.connection.status)
        statusObserver = NotificationCenter.default.addObserver(
            forName: .NEVPNStatusDidChange,
            object: mgr.connection,
            queue: .main
        ) { [weak self] _ in
            let status = mgr.connection.status
            Task { @MainActor in
                self?.updateVPNStatus(status)
            }
        }
    }

    private func updateVPNStatus(_ status: NEVPNStatus) {
        let wasConnected = isConnected
        vpnStatus = status
        if status == .connected && !wasConnected {
            traffic.reset()
            startTrafficPolling()
        } else if status != .connected && !localRunning {
            stopTrafficPolling()
        }
    }

    private func stopTrafficPolling() {
        trafficTask?.cancel()
        trafficTask = nil
        traffic.clear()
    }

    private func startTrafficPolling() {
        trafficTask?.cancel()
        trafficTask = Task { [weak self] in
            while !Task.isCancelled {
                if let client = self?.client, let snap = try? client.traffic() {
                    self?.traffic.record(upload: snap.upload, download: snap.download)
                }
                try? await Task.sleep(for: .seconds(1))
            }
        }
    }

    private func perform(_ work: @escaping () async throws -> Void) async {
        guard !busy else { return }
        busy = true
        errorMessage = nil
        defer { busy = false }
        do { try await work() }
        catch { errorMessage = error.localizedDescription }
    }

    func reloadRules() {
        guard let client else {
            rules = []
            return
        }
        var err: NSError?
        let raw = client.rulesJSON(&err)
        guard err == nil,
              let data = raw.data(using: .utf8),
              let decoded = try? JSONDecoder().decode([RuleItem].self, from: data) else {
            rules = []
            return
        }
        rules = decoded
    }

    func reloadKernelMemory() {
        kernelMemory = client?.kernelMemory() ?? 0
        allowLAN = client?.allowLAN() ?? false
    }

    func setAllowLAN(_ enabled: Bool) {
        allowLAN = enabled
        do {
            try client?.setAllowLAN(enabled)
            showToast(enabled ? "已开启局域网共享" : "已关闭局域网共享")
        } catch {
            allowLAN = client?.allowLAN() ?? false
            errorMessage = error.localizedDescription
        }
    }

    func flushDNS() {
        Task {
            guard let client else { return }
            do {
                try client.flushDNS()
                showToast("已清空 DNS 与 FakeIP 缓存")
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    func updateProviders() {
        Task {
            await perform { [self] in
                guard let client else { return }
                try client.updateProviders()
                showToast("已更新全部外部 Provider")
            }
        }
    }

    static func sharedContainerURL() -> URL {
        if let groupURL = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: appGroup),
           (try? FileManager.default.createDirectory(at: groupURL, withIntermediateDirectories: true)) != nil {
            return groupURL
        }
        let fallback = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("dit", isDirectory: true)
        try? FileManager.default.createDirectory(at: fallback, withIntermediateDirectories: true)
        return fallback
    }
}
