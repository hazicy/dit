import Foundation

enum NavTab: String, CaseIterable, Identifiable {
    case dashboard = "概览"
    case proxies = "代理"
    case subscriptions = "订阅"
    case settings = "设置"

    var id: String { rawValue }

    var icon: String {
        switch self {
        case .dashboard: "house"
        case .proxies: "globe"
        case .subscriptions: "books.vertical"
        case .settings: "gearshape"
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
        case .default: "arrow.up.arrow.down"
        case .delay: "bolt"
        case .name: "textformat"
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
    let icon: String?
    let proxies: [String]
    let memberTypes: [String: String]?
    let memberDelays: [String: Int64]?

    enum CodingKeys: String, CodingKey {
        case name, type, now, icon, proxies
        case memberTypes = "member_types"
        case memberDelays = "member_delays"
    }

    var metaLabel: String {
        "\(type) · \(proxies.count)"
    }
}
