import Foundation

enum NavTab: String, CaseIterable, Identifiable {
    case dashboard = "概览"
    case proxies = "代理"
    case connections = "连接"
    case subscriptions = "订阅"
    case settings = "设置"

    var id: String { rawValue }

    var icon: String {
        switch self {
        case .dashboard: "lucide-house"
        case .proxies: "lucide-globe"
        case .connections: "lucide-activity"
        case .subscriptions: "lucide-library"
        case .settings: "lucide-settings"
        }
    }
}

enum RoutingMode: String, CaseIterable, Identifiable {
    case rule
    case global
    case direct

    var id: String { rawValue }

    var title: String {
        switch self {
        case .rule: "规则"
        case .global: "全局"
        case .direct: "直连"
        }
    }

    var hint: String {
        switch self {
        case .rule: "按分流规则自动决定直连或代理"
        case .global: "所有流量均通过代理节点转发"
        case .direct: "所有流量直接连接，不经过代理"
        }
    }
}

enum ProxySortMode: Int, CaseIterable {
    case `default` = 0
    case delay = 1
    case name = 2

    var title: String {
        switch self {
        case .default: "默认"
        case .delay: "按延迟"
        case .name: "按名称"
        }
    }

    var icon: String {
        switch self {
        case .default: "lucide-arrow-up-down"
        case .delay: "lucide-zap"
        case .name: "lucide-type"
        }
    }

    var next: ProxySortMode {
        ProxySortMode(rawValue: (rawValue + 1) % Self.allCases.count) ?? .default
    }
}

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
    let resolvedNow: String?
    let fixed: String?
    let icon: String?
    let proxies: [String]
    let memberTypes: [String: String]?
    let memberDelays: [String: Int64]?

    enum CodingKeys: String, CodingKey {
        case name, type, now, fixed, icon, proxies
        case resolvedNow = "resolved_now"
        case memberTypes = "member_types"
        case memberDelays = "member_delays"
    }

    var isFixed: Bool {
        !(fixed ?? "").isEmpty
    }

    var nowDisplay: String {
        if let resolvedNow, !resolvedNow.isEmpty, resolvedNow != now {
            return "\(now) → \(resolvedNow)"
        }
        return now
    }

    var isSelectable: Bool {
        switch type.lowercased() {
        case "selector", "select", "urltest", "url-test", "fallback": true
        default: false
        }
    }

    var metaLabel: String {
        "\(Self.formatType(type)) · \(proxies.count)"
    }

    static func formatType(_ raw: String) -> String {
        switch raw.lowercased() {
        case "selector", "select": "手动"
        case "urltest", "url-test": "自动"
        case "fallback": "故障转移"
        case "loadbalance", "load-balance": "负载均衡"
        case "shadowsocks", "ss": "SS"
        case "shadowsocksr", "ssr": "SSR"
        case "vmess": "VMess"
        case "vless": "VLESS"
        case "trojan": "Trojan"
        case "hysteria2": "Hy2"
        case "hysteria": "Hysteria"
        case "tuic": "TUIC"
        case "anytls": "AnyTLS"
        case "wireguard": "WG"
        case "direct": "直连"
        case "reject": "拒绝"
        default: raw
        }
    }
}

struct SubscriptionDetail: Hashable, Decodable {
    let source: String
    let upload: Int64?
    let download: Int64?
    let total: Int64?
    let expire: Int64?

    var isRemote: Bool {
        let lower = source.lowercased()
        return lower.hasPrefix("https://") || lower.hasPrefix("http://")
    }

    var usedBytes: Double? {
        guard upload != nil || download != nil else { return nil }
        return Double((upload ?? 0) + (download ?? 0))
    }

    var usageProgress: Double? {
        guard let used = usedBytes, let total, total > 0 else { return nil }
        return min(max(used / Double(total), 0), 1)
    }

    private static let expireFormatter: DateFormatter = {
        let fmt = DateFormatter()
        fmt.dateFormat = "yyyy-MM-dd"
        return fmt
    }()

    var usageText: String? {
        var parts: [String] = []
        if let used = usedBytes, let total, total > 0 {
            parts.append("已用 \(TrafficMonitor.formatBytes(used)) / \(TrafficMonitor.formatBytes(Double(total)))")
        }
        if let expire, expire > 0 {
            let date = Date(timeIntervalSince1970: TimeInterval(expire))
            parts.append("到期 \(Self.expireFormatter.string(from: date))")
        }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }
}

struct Connection: Identifiable, Hashable, Decodable {
    let id: String
    let host: String
    let network: String
    let rule: String
    let chains: [String]
    let upload: Int64
    let download: Int64
    let start: Int64

    var chainSummary: String {
        chains.reversed().joined(separator: " → ")
    }
}

struct LogEntry: Identifiable, Hashable, Decodable {
    let time: String
    let level: String
    let message: String

    var id: String { "\(time)-\(level)-\(message)" }

    var shortTime: String {
        if let tIdx = time.firstIndex(of: "T") {
            let afterT = time[time.index(after: tIdx)...]
            return String(afterT.prefix(8))
        }
        return time
    }
}
