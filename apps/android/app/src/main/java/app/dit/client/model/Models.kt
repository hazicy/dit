package app.dit.client.model

enum class NavTab(val label: String) {
    Dashboard("概览"),
    Proxies("代理"),
    Connections("连接"),
    Subscriptions("订阅"),
    Settings("设置")
}

enum class RoutingMode(val key: String, val label: String, val hint: String) {
    Rule("rule", "规则", "按分流规则自动决定直连或代理"),
    Global("global", "全局", "所有流量均通过代理节点转发"),
    Direct("direct", "直连", "所有流量直接连接，不经过代理");

    companion object {
        fun fromKey(key: String): RoutingMode =
            entries.find { it.key == key } ?: Rule
    }
}

enum class ProxySortMode(val label: String) {
    Default("默认"),
    Delay("按延迟"),
    Name("按名称");

    fun next(): ProxySortMode = entries[(ordinal + 1) % entries.size]
}

data class Node(
    val id: Long,
    val name: String,
    val feed: String,
    val protocol: String
)

data class ProxyGroup(
    val name: String,
    val type: String,
    val now: String,
    val resolvedNow: String = "",
    val fixed: String = "",
    val proxies: List<String>,
    val memberTypes: Map<String, String> = emptyMap(),
    val memberDelays: Map<String, Long> = emptyMap()
) {
    val isFixed: Boolean get() = fixed.isNotEmpty()

    val nowDisplay: String
        get() = if (resolvedNow.isNotEmpty() && resolvedNow != now) "$now → $resolvedNow" else now

    val isSelectable: Boolean
        get() = when (type.lowercase()) {
            "selector", "select", "urltest", "url-test", "fallback" -> true
            else -> false
        }

    val metaLabel: String get() = "${formatType(type)} · ${proxies.size}"

    companion object {
        fun formatType(raw: String): String = when (raw.lowercase()) {
            "selector", "select" -> "手动"
            "urltest", "url-test" -> "自动"
            "fallback" -> "故障转移"
            "loadbalance", "load-balance" -> "负载均衡"
            "shadowsocks", "ss" -> "SS"
            "shadowsocksr", "ssr" -> "SSR"
            "vmess" -> "VMess"
            "vless" -> "VLESS"
            "trojan" -> "Trojan"
            "hysteria2" -> "Hy2"
            "hysteria" -> "Hysteria"
            "tuic" -> "TUIC"
            "anytls" -> "AnyTLS"
            "wireguard" -> "WG"
            "direct" -> "直连"
            "reject" -> "拒绝"
            else -> raw
        }
    }
}

data class SubscriptionDetail(
    val source: String,
    val upload: Long? = null,
    val download: Long? = null,
    val total: Long? = null,
    val expire: Long? = null
) {
    val isRemote: Boolean
        get() = source.startsWith("https://", true) || source.startsWith("http://", true)

    val usedBytes: Double?
        get() = if (upload != null || download != null) ((upload ?: 0L) + (download ?: 0L)).toDouble() else null

    val usageProgress: Float?
        get() {
            val used = usedBytes ?: return null
            val t = total ?: return null
            if (t <= 0L) return null
            return (used / t.toDouble()).toFloat().coerceIn(0f, 1f)
        }
}

data class LogEntry(
    val time: String,
    val level: String,
    val message: String
) {
    val shortTime: String
        get() {
            val t = time.indexOf('T')
            return if (t >= 0 && t + 9 <= time.length) time.substring(t + 1, t + 9) else time
        }
}

data class Connection(
    val id: String,
    val host: String,
    val network: String,
    val rule: String,
    val chains: List<String>,
    val upload: Long,
    val download: Long,
    val start: Long
) {
    val chainSummary: String get() = chains.reversed().joinToString(" → ")
}
