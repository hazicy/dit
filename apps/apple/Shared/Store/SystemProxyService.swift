import Foundation

#if os(macOS)
enum SystemProxyService {
    static func apply(enabled: Bool, host: String = "127.0.0.1", port: Int = CoreStore.listenPort) async throws {
        try await Task.detached(priority: .userInitiated) {
            try applySync(enabled: enabled, host: host, port: port)
        }.value
    }

    static func clearSync() {
        try? applySync(enabled: false)
    }

    private static func applySync(enabled: Bool, host: String = "127.0.0.1", port: Int = CoreStore.listenPort) throws {
        let services = activeNetworkServices()
        guard !services.isEmpty else { return }
        for service in services {
            if enabled {
                try runNetworkSetup(["-setwebproxy", service, host, "\(port)"])
                try runNetworkSetup(["-setsecurewebproxy", service, host, "\(port)"])
                try runNetworkSetup(["-setwebproxystate", service, "on"])
                try runNetworkSetup(["-setsecurewebproxystate", service, "on"])
            } else {
                try runNetworkSetup(["-setwebproxystate", service, "off"])
                try runNetworkSetup(["-setsecurewebproxystate", service, "off"])
            }
        }
    }

    private static func activeNetworkServices() -> [String] {
        guard let output = try? runNetworkSetup(["-listallnetworkservices"]) else { return [] }
        return output
            .components(separatedBy: .newlines)
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty && !$0.hasPrefix("An asterisk") && !$0.hasPrefix("*") }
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
