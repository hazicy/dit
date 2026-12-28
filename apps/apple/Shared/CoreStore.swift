import Foundation
import NetworkExtension
import Observation
import Mobile

struct Node: Identifiable, Hashable {
    let id: Int64
    let name: String
    let subscription: String
    let protocolName: String
}

struct ProxyGroup: Identifiable, Hashable, Decodable {
    var id: String { name }
    let name: String
    let type: String
    let now: String
    let proxies: [String]
}

@MainActor
@Observable
final class CoreStore {
    static let appGroup = "group.app.dit.client"
    static let tunnelBundleID = "app.dit.client.tunnel"

    var nodes: [Node] = []
    var groups: [ProxyGroup] = []
    var activeGroup: String = "PROXY"
    var selectedNodeID: Int64? {
        didSet {
            if let id = selectedNodeID { try? client?.setSelectedNode(id) }
        }
    }
    var routingMode: String = "global"
    var tunEnabled: Bool = true
    var systemProxyEnabled: Bool = false
    var delays: [Int64: Int64] = [:]
    var vpnStatus: NEVPNStatus = .disconnected
    var errorMessage: String?
    var busy = false

    private var client: MobileClient?
    private var manager: NETunnelProviderManager?
    private var statusObserver: NSObjectProtocol?

    var isConnected: Bool { vpnStatus == .connected }
    var isTransitioning: Bool { vpnStatus == .connecting || vpnStatus == .disconnecting || vpnStatus == .reasserting }

    var subscriptions: [String] {
        Array(Set(nodes.map(\.subscription))).sorted()
    }

    func bootstrap() async {
        do {
            let root = Self.sharedContainerURL().path
            var err: NSError?
            client = MobileOpen(root, &err)
            if let err { throw err }
            routingMode = client?.routingMode() ?? "global"
            if let saved = client?.selectedNode(), saved > 0 {
                selectedNodeID = saved
            }
            try reloadNodes()
            try await loadTunnelManager()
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
    }

    func reloadGroups() {
        guard let client else { return }
        var err: NSError?
        let json = client.groupsJSON(&err)
        if err == nil,
           let data = json.data(using: .utf8),
           let decoded = try? JSONDecoder().decode([ProxyGroup].self, from: data) {
            groups = decoded
            if !groups.contains(where: { $0.name == activeGroup }) {
                activeGroup = groups.first?.name ?? "PROXY"
            }
        }
    }

    func selectGroupProxy(_ group: String, name: String) {
        do {
            try client?.selectGroupProxy(group, name: name)
            reloadGroups()
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func addFeed(id: String, input: String) async {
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
        }
    }

    func refreshFeed(_ id: String) async {
        await perform {
            try self.client?.refresh(id)
            try self.reloadNodes()
        }
    }

    func removeFeed(_ id: String) async {
        await perform {
            try self.client?.remove(id)
            try self.reloadNodes()
        }
    }

    func selectProxy(_ name: String) {
        do {
            try client?.selectProxy(name)
            if name == "AUTO" {
                selectedNodeID = nil
            } else if name.hasPrefix("node-"), let id = Int64(name.dropFirst(5)) {
                selectedNodeID = id
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    func testAllDelays() async {
        guard let client else { return }
        let json: String = await Task.detached {
            var err: NSError?
            let res = client.testAllDelaysJSON(&err)
            return err == nil ? res : "{}"
        }.value
        if let data = json.data(using: .utf8),
           let raw = try? JSONSerialization.jsonObject(with: data) as? [String: NSNumber] {
            var next: [Int64: Int64] = [:]
            for (k, v) in raw {
                if let id = Int64(k) { next[id] = v.int64Value }
            }
            delays = next
        }
    }

    func setRoutingMode(_ mode: String) {
        do {
            try client?.setRoutingMode(mode)
            routingMode = mode
        } catch {
            errorMessage = error.localizedDescription
        }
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

    func toggleConnection() async {
        await perform {
            guard let manager = self.manager else { return }
            if self.isConnected || self.isTransitioning {
                manager.connection.stopVPNTunnel()
                return
            }
            guard !self.nodes.isEmpty else { return }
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
        vpnStatus = mgr.connection.status
        statusObserver = NotificationCenter.default.addObserver(
            forName: .NEVPNStatusDidChange,
            object: mgr.connection,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor in
                self?.vpnStatus = mgr.connection.status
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

    static func sharedContainerURL() -> URL {
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: appGroup)
            ?? FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
                .appendingPathComponent("dit", isDirectory: true)
    }
}
