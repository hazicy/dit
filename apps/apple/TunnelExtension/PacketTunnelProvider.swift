import Foundation
import NetworkExtension
import Mobile

final class PacketTunnelProvider: NEPacketTunnelProvider {
    private static let appGroup = "group.app.dit.client"
    private var client: MobileClient?

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        let nodeID = (options?["nodeID"] as? NSNumber)?.int64Value ?? 0

        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "127.0.0.1")
        settings.mtu = NSNumber(value: MobileTunMTU)

        let ipv4 = NEIPv4Settings(addresses: [MobileTunIPv4Address], subnetMasks: [MobileTunIPv4Mask])
        ipv4.includedRoutes = [NEIPv4Route.default()]
        settings.ipv4Settings = ipv4

        let ipv6 = NEIPv6Settings(addresses: [MobileTunIPv6Address], networkPrefixLengths: [NSNumber(value: MobileTunIPv6Prefix)])
        ipv6.includedRoutes = [NEIPv6Route.default()]
        settings.ipv6Settings = ipv6

        settings.dnsSettings = NEDNSSettings(servers: [MobileTunDNS])
        setTunnelNetworkSettings(settings) { [weak self] error in
            if let error {
                completionHandler(error)
                return
            }
            guard let self else {
                completionHandler(nil)
                return
            }
            do {
                guard let fd = self.packetFlow.value(forKeyPath: "socket.fileDescriptor") as? Int32, fd >= 0 else {
                    throw NSError(domain: "app.dit.tunnel", code: 2, userInfo: [
                        NSLocalizedDescriptionKey: "Unable to obtain TUN file descriptor"
                    ])
                }

                let root = FileManager.default
                    .containerURL(forSecurityApplicationGroupIdentifier: Self.appGroup)?
                    .path ?? NSTemporaryDirectory()

                var err: NSError?
                guard let core = MobileOpen(root, &err) else {
                    throw err ?? NSError(domain: "app.dit.tunnel", code: 3)
                }
                try core.start(fd, node: nodeID)
                self.client = core
                completionHandler(nil)
            } catch {
                completionHandler(error)
            }
        }
    }

    override func handleAppMessage(_ messageData: Data) async -> Data? {
        guard let client, let request = String(data: messageData, encoding: .utf8) else { return nil }
        let response: String = client.invoke(request)
        return Data(response.utf8)
    }

    override func stopTunnel(with reason: NEProviderStopReason) async {
        client?.stop()
        try? client?.close()
        client = nil
    }
}
