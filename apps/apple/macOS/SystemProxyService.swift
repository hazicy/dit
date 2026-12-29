import Foundation

#if os(macOS)
import SystemConfiguration
import Network

struct ProxyBypass: Equatable, Sendable {
    static let local = ["*.local", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "fc00::/7", "fe80::/10"]
    static let defaults = ["localhost", "127.0.0.0/8", "::1"]
    var bypassLAN = true
    var entries = defaults

    static var saved: Self {
        let prefs = UserDefaults.standard
        return Self(bypassLAN: prefs.object(forKey: "proxy.bypassLAN") as? Bool ?? true,
                    entries: prefs.stringArray(forKey: "proxy.exceptions") ?? defaults)
    }

    static func valid(_ entry: String) -> Bool {
        let parts = entry.components(separatedBy: "/")
        guard parts.count <= 2, !entry.contains("%") else { return false }
        let host = parts[0]
        if IPv4Address(host) != nil || IPv6Address(host) != nil {
            if parts.count == 1 { return true }
            guard let bits = Int(parts[1]), String(bits) == parts[1] else { return false }
            return (0...(IPv4Address(host) == nil ? 128 : 32)).contains(bits)
        }
        let domain = host.hasPrefix("*.") ? String(host.dropFirst(2)) : host
        guard parts.count == 1, host.lowercased() != "empty", domain.count <= 253,
              !domain.allSatisfy({ $0.isNumber || $0 == "." }) else { return false }
        return domain.components(separatedBy: ".").allSatisfy { label in
            (1...63).contains(label.count) && !label.hasPrefix("-") && !label.hasSuffix("-")
                && label.allSatisfy { $0.isASCII && ($0.isLetter || $0.isNumber || $0 == "-") }
        }
    }

    func merge(current: [String], owned: [String], enabled: Bool) -> (list: [String], added: [String]) {
        let ownedKeys = Set(owned.map { $0.lowercased() })
        let base = current.filter { !ownedKeys.contains($0.lowercased()) }
        var seen = Set(base.map { $0.lowercased() })
        let requested = entries + (bypassLAN ? Self.local : [])
        let added = enabled ? requested.filter { seen.insert($0.lowercased()).inserted } : []
        return (base + added, added)
    }
}

enum SystemProxyService {
    private static let lock = NSLock()

    static func save(_ settings: ProxyBypass, active: Bool) async throws {
        try await Task.detached {
            try lock.withLock {
                if active { try updateBypass(settings, enabled: true, services: activeNetworkServices()) }
                UserDefaults.standard.set(settings.bypassLAN, forKey: "proxy.bypassLAN")
                UserDefaults.standard.set(settings.entries, forKey: "proxy.exceptions")
            }
        }.value
    }

    static func apply(enabled: Bool, host: String = "127.0.0.1", port: Int = CoreStore.listenPort) async throws {
        try await Task.detached(priority: .userInitiated) {
            try applySync(enabled: enabled, host: host, port: port)
        }.value
    }

    static func clearSync() {
        try? applySync(enabled: false)
    }

    private static func applySync(enabled: Bool, host: String = "127.0.0.1", port: Int = CoreStore.listenPort) throws {
        lock.lock()
        defer { lock.unlock() }
        let services = activeNetworkServices()
        guard !services.isEmpty else { return }
        if enabled {
            try updateBypass(.saved, enabled: true, services: services)
            do {
                for service in services {
                    try runNetworkSetup(["-setwebproxy", service, host, "\(port)"])
                    try runNetworkSetup(["-setsecurewebproxy", service, host, "\(port)"])
                }
            } catch {
                try? updateBypass(.saved, enabled: false, services: services)
                throw error
            }
        } else {
            var firstError: Error?
            for service in services {
                do {
                    try runNetworkSetup(["-setwebproxystate", service, "off"])
                    try runNetworkSetup(["-setsecurewebproxystate", service, "off"])
                } catch {
                    firstError = firstError ?? error
                }
            }
            do {
                try updateBypass(.saved, enabled: false, services: services)
            } catch {
                firstError = firstError ?? error
            }
            if let firstError { throw firstError }
        }
    }

    // Read structured preferences so an empty list never depends on networksetup's locale.
    private static func updateBypass(_ settings: ProxyBypass, enabled: Bool, services: [String]) throws {
        guard let prefs = SCPreferencesCreate(nil, "Dit" as CFString, nil),
              let set = SCNetworkSetCopyCurrent(prefs),
              let networks = SCNetworkSetCopyServices(set) as? [SCNetworkService] else {
            throw CocoaError(.fileReadUnknown)
        }
        let key = "proxy.managedExceptions"
        let defaults = UserDefaults.standard
        let originalManaged = defaults.dictionary(forKey: key) as? [String: [String]] ?? [:]
        var managed = originalManaged
        var changes: [(name: String, id: String, before: [String])] = []
        func write(_ name: String, _ values: [String]) throws {
            try runNetworkSetup(["-setproxybypassdomains", name] + (values.isEmpty ? ["Empty"] : values))
        }
        do {
            for network in networks {
                guard let name = SCNetworkServiceGetName(network) as String?, services.contains(name),
                      let id = SCNetworkServiceGetServiceID(network) as String?,
                      let proxy = SCNetworkServiceCopyProtocol(network, kSCNetworkProtocolTypeProxies) else { continue }
                let config = SCNetworkProtocolGetConfiguration(proxy) as? [String: Any]
                let current = config?[kSCPropNetProxiesExceptionsList as String] as? [String] ?? []
                let owned = managed[id] ?? []
                let next = settings.merge(current: current, owned: owned, enabled: enabled)
                if next.list != current {
                    try write(name, next.list)
                    changes.append((name, id, current))
                }
                managed[id] = next.added.isEmpty ? nil : next.added
            }
        } catch {
            var restored = originalManaged
            for change in changes.reversed() {
                do {
                    try write(change.name, change.before)
                } catch {
                    restored[change.id] = managed[change.id]
                }
            }
            defaults.set(restored, forKey: key)
            throw error
        }
        defaults.set(managed, forKey: key)
    }

    private static func activeNetworkServices() -> [String] {
        guard let prefs = SCPreferencesCreate(nil, "Dit" as CFString, nil),
              let set = SCNetworkSetCopyCurrent(prefs),
              let networks = SCNetworkSetCopyServices(set) as? [SCNetworkService] else { return [] }
        return networks.compactMap { network in
            guard SCNetworkServiceGetEnabled(network),
                  let name = SCNetworkServiceGetName(network) as String?, !name.isEmpty else { return nil }
            return name
        }
    }

    @discardableResult
    private static func runNetworkSetup(_ args: [String]) throws -> String {
        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: "/usr/sbin/networksetup")
        proc.arguments = args
        let pipe = Pipe()
        proc.standardOutput = pipe
        proc.standardError = pipe
        try proc.run()
        proc.waitUntilExit()
        let data = pipe.fileHandleForReading.readDataToEndOfFile()
        let out = String(data: data, encoding: .utf8) ?? ""
        if proc.terminationStatus != 0 {
            throw NSError(domain: "SystemProxy", code: Int(proc.terminationStatus), userInfo: [
                NSLocalizedDescriptionKey: out.isEmpty ? "配置系统代理失败" : out.trimmingCharacters(in: .whitespacesAndNewlines)
            ])
        }
        return out
    }
}
#endif
