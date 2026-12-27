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

@MainActor
@Observable
final class CoreStore {
    static let appGroup = "group.app.dit.client"
    static let tunnelBundleID = "app.dit.client.tunnel"

    var nodes: [Node] = []
    var selectedNodeID: Int64? {
        didSet {
            if let id = selectedNodeID { try? client?.setSelectedNode(id) }
        }
    }
    var routingMode: String = "global"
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
    }

    func addFeed(id: String, input: String) async {
        await perform {
            guard let client else { return }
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
            guard let nodeID = self.selectedNodeID else { return }
            try manager.connection.startVPNTunnel(options: [
                "nodeID": NSNumber(value: nodeID)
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
