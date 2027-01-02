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
    var liveTraffic: RtLiveTraffic?
    var subscriptionDetails: [String: RtDetail] = [:]
    var logs: [LogEntry] = []
    private(set) var rules: [RtRule] = []
    private(set) var rulesRevision = 0
    var kernelMemory: Int64 = 0
    var selectedNodeID: Int64? {
        didSet {
            if let id = selectedNodeID {
                Task { _ = try? await apiSetSelectedNode(id) }
            }
        }
    }
    var routingMode: RoutingMode = .rule
    var mixedPort: Int = listenPort
    var allowLAN: Bool = false
    var launchAtLogin: Bool = false
    var tunEnabled: Bool = false
    var systemProxyEnabled: Bool = false
    var localRunning: Bool = false
    var localConnecting: Bool = false
    var daemonRunning: Bool = false
    var daemonInstalled: Bool = false
    var delays: [Int64: Int64] = [:]
    var testingNodes: Set<Int64> = []
    var testingGroups: Set<String> = []
    var isTestingAll: Bool = false
    var vpnStatus: NEVPNStatus = .disconnected
    var errorMessage: String?
    var toastMessage: String?
    var busy = false
    var isMainWindowVisible: Bool = true

    let traffic = TrafficMonitor()

    private var nodesByName: [String: Node] = [:]

    private var client: MobileClient?
    private var manager: NETunnelProviderManager?
    private var statusObserver: NSObjectProtocol?
    private var trafficTask: Task<Void, Never>?
    private var toastTask: Task<Void, Never>?

    var mixedProxyAddress: String { "http://127.0.0.1:\(mixedPort)" }

    var isConnected: Bool { vpnStatus == .connected || localRunning || daemonRunning }
    var isTransitioning: Bool {
        localConnecting || vpnStatus == .connecting || vpnStatus == .disconnecting || vpnStatus == .reasserting
    }

    var statusText: String {
        if localConnecting { return "正在连接…" }
        if localRunning || daemonRunning { return "已连接" }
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
        nodesByName[name]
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
            if let raw = try? await apiRoutingMode(), let mode = RoutingMode(rawValue: raw) {
                routingMode = mode
            }
            if let port = try? await apiMixedPort(), port > 0 {
                mixedPort = port
            }
            #if os(macOS)
            launchAtLogin = SMAppService.mainApp.status == .enabled
            tunEnabled = (try? await apiTUNEnabled()) ?? false
            systemProxyEnabled = (try? await apiGetSetting("system_proxy_enabled")) == "true"
            #endif
            if let saved = try? await apiSelectedNode(), saved > 0 {
                selectedNodeID = saved
            }
            try await reloadNodes()
            #if os(macOS)
            daemonInstalled = DaemonClient.isInstalled
            #if !DEBUG
            if let ping = DaemonClient.ping(), ping.active, ping.home == root {
                daemonRunning = true
                startTrafficUpdates()
                reloadGroups()
            }
            #endif
            if !daemonRunning && !daemonInstalled && !nodes.isEmpty {
                Task { [weak self] in
                    guard let self else { return }
                    if (try? await self.apiStartCore()) == true {
                        self.invalidateRules()
                    }
                    self.reloadGroups()
                }
            }
            #else
            try? await loadTunnelManager()
            #endif
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func reloadNodes() async throws {
        invalidateRules()
        let list = try await apiNodes()
        let mapped = list.map { Node(id: $0.id, name: $0.name, subscription: $0.subscription, protocolName: $0.protocolName) }
        nodes = mapped
        nodesByName = Dictionary(mapped.map { ($0.name, $0) }, uniquingKeysWith: { first, _ in first })
        if selectedNodeID == nil || !nodes.contains(where: { $0.id == selectedNodeID }) {
            selectedNodeID = nodes.first?.id
        }
        reloadGroups()
        reloadSubscriptionDetails()
    }

    func reloadSubscriptionDetails() {
        Task {
            if let decoded = try? await apiDetails() {
                subscriptionDetails = decoded
            }
        }
    }

    func reloadLogs() {
        Task {
            if let decoded = try? await apiLogs() {
                let next = decoded.map { LogEntry(time: $0.time, level: $0.level, message: $0.message) }
                if next != logs { logs = next }
            }
        }
    }

    /// Streams live log entries from the daemon (push) when running in daemon mode,
    /// falling back to a visibility-gated refresh in local/mobile mode.
    func streamLogs() async {
        #if os(macOS)
        if daemonRunning {
            do {
                for try await event in DaemonClient.streamLogs() {
                    if Task.isCancelled { return }
                    switch event {
                    case .snapshot(let batch):
                        if batch != logs { logs = batch }
                    case .entry(let entry):
                        logs.append(entry)
                        if logs.count > 500 {
                            logs.removeFirst(logs.count - 500)
                        }
                    }
                }
            } catch {
                if Task.isCancelled { return }
            }
            return
        }
        #endif
        while !Task.isCancelled {
            if let decoded = try? await apiLogs() {
                let next = decoded.map { LogEntry(time: $0.time, level: $0.level, message: $0.message) }
                if next != logs { logs = next }
            }
            try? await Task.sleep(for: .seconds(2))
        }
    }

    func reloadGroups() {
        Task {
            if let decoded = try? await apiGroups() {
                groups = decoded.map {
                    ProxyGroup(
                        name: $0.name,
                        type: $0.type,
                        typeLabel: $0.typeLabel,
                        selectable: $0.selectable,
                        now: $0.now,
                        resolvedNow: $0.resolvedNow,
                        fixed: $0.fixed,
                        icon: $0.icon,
                        proxies: $0.proxies,
                        memberTypes: $0.memberTypes,
                        memberDelays: $0.memberDelays
                    )
                }
            }
        }
    }

    func reloadConnections() async {
        if let decoded = try? await apiConnections() {
            let next = decoded.map {
                Connection(
                    id: $0.id,
                    host: $0.host,
                    network: $0.network,
                    rule: $0.rule,
                    chains: $0.chains,
                    upload: $0.upload,
                    download: $0.download,
                    start: $0.start
                )
            }.sorted { $0.start > $1.start }
            if next != connections { connections = next }
        }
    }

    func closeConnection(_ id: String) {
        Task {
            _ = try? await apiCloseConnection(id)
            await reloadConnections()
        }
    }

    func closeAllConnections() {
        Task {
            _ = try? await apiCloseAllConnections()
            await reloadConnections()
            showToast("已断开全部连接")
        }
    }

    func selectGroupProxy(_ group: String, name: String) {
        Task {
            do {
                _ = try await apiSelectGroupProxy(RtGroupProxy(group: group, name: name))
                reloadGroups()
                showToast("已切换 \(group) → \(name)")
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    func unfixGroupProxy(_ group: String) {
        Task {
            do {
                _ = try await apiUnfixGroupProxy(group)
                reloadGroups()
                showToast("已恢复 \(group) 自动选择")
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    func addFeed(id: String, input: String) async -> Bool {
        var succeeded = false
        await perform {
            let trimmed = input.trimmingCharacters(in: .whitespacesAndNewlines)
            let lower = trimmed.lowercased()
            if lower.hasPrefix("https://") || lower.hasPrefix("http://") {
                _ = try await self.apiSubscribe(RtFeed(id: id, source: trimmed))
            } else {
                _ = try await self.apiImportFeed(RtFeed(id: id, source: trimmed))
            }
            try await self.reloadNodes()
            succeeded = true
            self.showToast("已添加订阅「\(id)」")
        }
        return succeeded
    }

    func refreshFeed(_ id: String) async {
        await perform {
            _ = try await self.apiRefreshFeed(id)
            try await self.reloadNodes()
            self.showToast("已更新「\(id)」")
        }
    }

    func refreshAllFeeds() async {
        let ids = subscriptions
        guard !ids.isEmpty else { return }
        await perform {
            for id in ids {
                _ = try await self.apiRefreshFeed(id)
            }
            try await self.reloadNodes()
            self.showToast("已更新全部 \(ids.count) 个订阅")
        }
    }

    func removeFeed(_ id: String) async {
        await perform {
            _ = try await self.apiRemoveFeed(id)
            try await self.reloadNodes()
            self.showToast("已删除「\(id)」")
        }
    }

    func setRoutingMode(_ mode: RoutingMode) {
        Task {
            do {
                _ = try await apiSetRoutingMode(mode.rawValue)
                routingMode = mode
                reloadGroups()
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    func setSubscriptionUpdateHours(_ id: String, hours: Int) {
        Task {
            do {
                _ = try await apiSetSubscriptionUpdateHours(RtSubscriptionUpdate(id: id, hours: hours))
                reloadSubscriptionDetails()
                showToast(hours > 0 ? "已开启「\(id)」每 \(hours) 小时自动更新" : "已关闭「\(id)」自动更新")
            } catch {
                errorMessage = error.localizedDescription
            }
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
        guard !isTestingAll else { return }
        isTestingAll = true
        defer { isTestingAll = false }
        if let raw = try? await apiTestAllDelays() {
            var next = delays
            for (k, v) in raw {
                if let id = Int64(k) { next[id] = v }
            }
            delays = next
        }
        reloadGroups()
        showToast("全部节点测速完成")
    }

    func testGroupDelays(_ group: ProxyGroup) async {
        guard !testingGroups.contains(group.name) else { return }
        testingGroups.insert(group.name)
        defer { testingGroups.remove(group.name) }

        if let raw = try? await apiTestGroupDelay(group.name) {
            var next = delays
            for (name, v) in raw {
                if let id = node(named: name)?.id { next[id] = v }
            }
            delays = next
        }
        reloadGroups()
    }

    func testDelay(for nodeID: Int64) async {
        guard testingNodes.insert(nodeID).inserted else { return }
        defer { testingNodes.remove(nodeID) }
        let ms = (try? await apiTestDelay(nodeID)) ?? -1
        delays[nodeID] = ms
    }

    func setMixedPort(_ port: Int) {
        Task {
            do {
                _ = try await apiSetMixedPort(port)
                mixedPort = port
                #if os(macOS)
                if isConnected && systemProxyEnabled {
                    try? await SystemProxyService.apply(enabled: true, port: port)
                }
                #endif
                showToast("混合监听端口已更新为 \(port)")
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    func setSystemProxy(_ enabled: Bool) {
        #if os(macOS)
        guard enabled != systemProxyEnabled else { return }
        systemProxyEnabled = enabled
        Task { _ = try? await apiSetSetting(RtSetting(key: "system_proxy_enabled", value: enabled ? "true" : "false")) }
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
                _ = try? await apiSetSetting(RtSetting(key: "system_proxy_enabled", value: enabled ? "false" : "true"))
                errorMessage = error.localizedDescription
            }
        }
        #else
        systemProxyEnabled = enabled
        #endif
    }

    func setTUNEnabled(_ enabled: Bool) {
        guard enabled != tunEnabled else { return }
        tunEnabled = enabled
        #if os(macOS)
        Task {
            do {
                if enabled && localRunning {
                    try await performThrowing {
                        try await self.startDaemon(enableTUN: true)
                    }
                } else {
                    _ = try await apiSetTUNEnabled(enabled)
                }
                guard tunEnabled == enabled else { return }
                showToast(enabled ? (isConnected ? "已开启 TUN 模式" : "连接后将自动开启 TUN 模式") : "已关闭 TUN 模式")
            } catch {
                guard tunEnabled == enabled else { return }
                tunEnabled = !enabled
                if case DaemonError.userCanceled = error { return }
                errorMessage = error.localizedDescription
            }
        }
        #endif
    }

    #if os(macOS)
    private func startLocalCore() async throws {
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
        self.startTrafficUpdates()
        self.reloadGroups()
    }

    private func startDaemon(enableTUN: Bool) async throws {
        self.localConnecting = true
        defer { self.localConnecting = false }
        try await DaemonClient.ensureInstalledAndRunning()
        self.localRunning = false
        self.stopTrafficUpdates()
        self.client?.stop()
        self.daemonInstalled = DaemonClient.isInstalled
        let root = Self.sharedContainerURL().path
        try await Task.detached {
            try DaemonClient.open(home: root)
        }.value
        self.daemonRunning = true
        do {
            _ = try await self.apiSetTUNEnabled(enableTUN)
            _ = try await self.apiConnectAll()
            self.invalidateRules()
        } catch {
            self.daemonRunning = false
            try? await Task.detached {
                try DaemonClient.stop()
            }.value
            throw error
        }
        if self.systemProxyEnabled {
            try await SystemProxyService.apply(enabled: true, port: self.mixedPort)
        }
        self.traffic.reset()
        self.startTrafficUpdates()
        self.reloadGroups()
    }
    #endif

    func cleanupOnTerminate() {
        if localRunning {
            client?.stop()
            localRunning = false
        }
        #if os(macOS)
        if daemonRunning {
            try? DaemonClient.stop()
            daemonRunning = false
        }
        if systemProxyEnabled {
            SystemProxyService.clearSync()
            systemProxyEnabled = false
        }
        #endif
    }

    func toggleConnection() async {
        await perform {
            #if os(macOS)
            if self.daemonRunning {
                self.daemonRunning = false
                self.stopTrafficUpdates()
                if self.systemProxyEnabled {
                    try? await SystemProxyService.apply(enabled: false)
                }
                try? await Task.detached {
                    try DaemonClient.stop()
                }.value
                return
            }
            #endif
            if self.localRunning {
                self.localRunning = false
                self.stopTrafficUpdates()
                #if os(macOS)
                if self.systemProxyEnabled {
                    try? await SystemProxyService.apply(enabled: false)
                }
                #endif
                _ = try? await self.apiPause()
                return
            }
            if self.vpnStatus == .connected || self.isTransitioning {
                self.manager?.connection.stopVPNTunnel()
                return
            }
            guard !self.nodes.isEmpty else { return }

            #if os(macOS)
            if self.tunEnabled || self.daemonInstalled {
                try await self.startDaemon(enableTUN: self.tunEnabled)
                return
            } else {
                try await self.startLocalCore()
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
            startTrafficUpdates()
        } else if status != .connected && !localRunning {
            stopTrafficUpdates()
        }
    }

    private var trafficVisible = false

    func setMainWindowVisible(_ visible: Bool) {
        guard isMainWindowVisible != visible else { return }
        isMainWindowVisible = visible
        syncTrafficSampling()
    }

    func setTrafficSamplingActive(_ active: Bool) {
        trafficVisible = active
        syncTrafficSampling()
    }

    private func syncTrafficSampling() {
        if trafficVisible && isMainWindowVisible && isConnected {
            if trafficTask == nil { startTrafficUpdates() }
        } else {
            trafficTask?.cancel()
            trafficTask = nil
        }
    }

    private func stopTrafficUpdates() {
        trafficTask?.cancel()
        trafficTask = nil
        traffic.clear()
    }

    private func startTrafficUpdates() {
        guard trafficVisible && isMainWindowVisible else { return }
        trafficTask?.cancel()
        trafficTask = Task { [weak self] in
            while !Task.isCancelled {
                guard let self else { return }
                do {
                    let sample = try await self.apiSample()
                    try Task.checkCancellation()
                    self.traffic.record(upload: sample.upload, download: sample.download)
                } catch {
                    if Task.isCancelled { return }
                    try? await Task.sleep(for: .seconds(1))
                }
            }
        }
    }

    private func perform(_ work: @escaping () async throws -> Void) async {
        do {
            try await performThrowing(work)
        } catch {
            #if os(macOS)
            if case DaemonError.userCanceled = error { return }
            #endif
            errorMessage = error.localizedDescription
        }
    }

    private func performThrowing(_ work: @escaping () async throws -> Void) async throws {
        guard !busy else { return }
        busy = true
        errorMessage = nil
        defer { busy = false }
        try await work()
    }

    func applyOverrides(_ overrides: RtOverrides) async throws -> RtRuntime {
        let runtime = try await apiApply(overrides)
        invalidateRules()
        return runtime
    }

    func refreshProviders() async throws {
        _ = try await apiUpdateProviders()
        invalidateRules()
    }

    private func invalidateRules() {
        rulesRevision += 1
    }

    func reloadRules() async {
        do {
            let snapshot = try await apiRules()
            guard !Task.isCancelled else { return }
            rules = snapshot
        } catch {
            guard !Task.isCancelled else { return }
            rules = []
            if isConnected { showToast("读取规则失败：\(error.localizedDescription)") }
        }
    }

    func toggleRule(_ rule: RtRule) {
        Task {
            let change = RtRuleChange(index: rule.index, generation: rule.generation, disabled: !rule.disabled)
            do {
                _ = try await apiSetRule(change)
            } catch { showToast(error.localizedDescription) }
            invalidateRules()
        }
    }

    func reloadKernelMemory() {
        Task {
            kernelMemory = Int64((try? await apiMemory()) ?? 0)
            allowLAN = (try? await apiAllowLAN()) ?? false
        }
    }

    func setAllowLAN(_ enabled: Bool) {
        allowLAN = enabled
        Task {
            do {
                _ = try await apiSetAllowLAN(enabled)
                showToast(enabled ? "已开启局域网共享" : "已关闭局域网共享")
            } catch {
                allowLAN = (try? await apiAllowLAN()) ?? false
                errorMessage = error.localizedDescription
            }
        }
    }

    func flushDNS() {
        Task {
            do {
                _ = try await apiFlushDNS()
                showToast("已清空 DNS 与 FakeIP 缓存")
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    func updateProviders() {
        Task {
            await perform { [self] in
                try await refreshProviders()
                showToast("已更新全部外部 Provider")
            }
        }
    }

    #if os(macOS)
    func installTUNDaemon() {
        Task {
            await perform { [self] in
                try await DaemonClient.ensureInstalledAndRunning()
                daemonInstalled = DaemonClient.isInstalled
                showToast("已安装 TUN 后台服务")
            }
        }
    }

    func uninstallTUNDaemon() {
        Task {
            await perform { [self] in
                if daemonRunning {
                    daemonRunning = false
                    stopTrafficUpdates()
                }
                try await DaemonClient.uninstall()
                daemonInstalled = DaemonClient.isInstalled
                tunEnabled = false
                showToast("已卸载 TUN 后台服务")
            }
        }
    }
    #endif

    func runtimeCall<T: Decodable & Sendable>(_ method: String) async throws -> T {
        try await runtimeCall(method, Optional<Int>.none)
    }

    func runtimeCall<P: Encodable, T: Decodable & Sendable>(_ method: String, _ params: P) async throws -> T {
        let request = try JSONEncoder().encode(Invocation(method: method, params: params))
        let reply: Reply<T>
        #if os(macOS)
        if daemonRunning {
            reply = try await Task.detached {
                let data = try DaemonClient.send(request)
                return try JSONDecoder().decode(Reply<T>.self, from: data)
            }.value
        } else {
            guard let client else { throw CocoaError(.fileReadUnknown) }
            reply = try await Task.detached {
                let text = client.invoke(String(decoding: request, as: UTF8.self))
                return try JSONDecoder().decode(Reply<T>.self, from: Data(text.utf8))
            }.value
        }
        #else
        if vpnStatus == .connected, let session = manager?.connection as? NETunnelProviderSession {
            let data: Data = try await withCheckedThrowingContinuation { continuation in
                do {
                    try session.sendProviderMessage(request) { response in
                        if let response {
                            continuation.resume(returning: response)
                        } else {
                            continuation.resume(throwing: CocoaError(.fileReadUnknown))
                        }
                    }
                } catch { continuation.resume(throwing: error) }
            }
            reply = try await Task.detached {
                try JSONDecoder().decode(Reply<T>.self, from: data)
            }.value
        } else {
            guard let client else { throw CocoaError(.fileReadUnknown) }
            reply = try await Task.detached {
                let text = client.invoke(String(decoding: request, as: UTF8.self))
                return try JSONDecoder().decode(Reply<T>.self, from: Data(text.utf8))
            }.value
        }
        #endif
        guard let result = reply.data else {
            let message = (reply.saved == true) ? "订阅变更已保存，但内核重载失败" : (reply.error ?? "未收到响应")
            throw NSError(domain: "dit.runtime", code: (reply.saved == true) ? 2 : 1, userInfo: [NSLocalizedDescriptionKey: message])
        }
        return result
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


private struct Invocation<T: Encodable>: Encodable {
    let method: String
    let params: T
}

private struct Reply<T: Decodable & Sendable>: Decodable, Sendable {
    let data: T?
    let error: String?
    let saved: Bool?
}
