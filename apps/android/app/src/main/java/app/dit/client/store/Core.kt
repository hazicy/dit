package app.dit.client.store

import app.dit.client.TunnelClient
import app.dit.client.model.Connection
import app.dit.client.model.LogEntry
import app.dit.client.model.Node
import app.dit.client.model.ProxyGroup
import app.dit.client.model.RuleItem
import app.dit.client.model.SubscriptionDetail
import mobile.Client
import mobile.Mobile
import org.json.JSONObject

class SubscriptionReloadException(message: String) : IllegalStateException(message)

object Core {
    private lateinit var client: Client

    fun open(root: String) {
        client = Mobile.open(root)
    }

    fun start(fd: Int, node: Long) = client.start(fd, node)
    fun stop() = client.stop()

    fun nodes(): List<Node> =
        RuntimeApi.nodes().map { Node(it.id, it.name, it.subscription, it.protocolName) }

    fun remove(id: String) { RuntimeApi.removeFeed(id) }
    fun refresh(id: String) { RuntimeApi.refreshFeed(id) }
    fun routingMode(): String = RuntimeApi.routingMode()
    fun setRoutingMode(mode: String) { RuntimeApi.setRoutingMode(mode) }
    fun setSubscriptionUpdateHours(id: String, hours: Int) {
        RuntimeApi.setSubscriptionUpdateHours(RtSubscriptionUpdate(id, hours))
    }
    fun mixedPort(): Int = RuntimeApi.mixedPort()
    fun setMixedPort(port: Int) { RuntimeApi.setMixedPort(port) }
    fun allowLAN(): Boolean = runCatching { RuntimeApi.allowLAN() }.getOrDefault(false)
    fun setAllowLAN(enabled: Boolean) { RuntimeApi.setAllowLAN(enabled) }
    fun kernelMemory(): Long = runCatching { RuntimeApi.memory() }.getOrDefault(0L)
    fun invokeRaw(raw: String): String = client.invoke(raw)

    internal fun call(method: String, params: Any? = null): Any {
        val request = JSONObject().put("method", method).put("params", params)
        val raw = TunnelClient.invokeIfActive(request.toString()) ?: client.invoke(request.toString())
        val reply = JSONObject(raw)
        if (reply.has("error")) {
            if (reply.optBoolean("saved", false)) {
                throw SubscriptionReloadException("订阅变更已保存，但内核重载失败")
            }
            error(reply.getString("error"))
        }
        return reply.get("data")
    }

    fun flushDNS() { RuntimeApi.flushDNS() }
    fun updateProviders() { RuntimeApi.updateProviders() }

    fun rules(): List<RuleItem> = runCatching {
        RuntimeApi.rules().map { r ->
            RuleItem(r.index, r.generation, r.disabled, r.type, r.payload, r.proxy, r.size ?: 0)
        }
    }.getOrDefault(emptyList())
    fun selectedNode(): Long = RuntimeApi.selectedNode()
    fun setSelectedNode(id: Long) { RuntimeApi.setSelectedNode(id) }
    fun selectProxy(name: String) { RuntimeApi.selectProxy(name) }
    fun selectGroupProxy(group: String, name: String) { RuntimeApi.selectGroupProxy(RtGroupProxy(group, name)) }
    fun unfixGroupProxy(group: String) { RuntimeApi.unfixGroupProxy(group) }

    fun groups(): List<ProxyGroup> = runCatching {
        RuntimeApi.groups().map { g ->
            ProxyGroup(
                name = g.name,
                type = g.type,
                typeLabel = g.typeLabel ?: "",
                isSelectable = g.selectable ?: false,
                now = g.now,
                resolvedNow = g.resolvedNow ?: "",
                fixed = g.fixed ?: "",
                proxies = g.proxies,
                memberTypes = g.memberTypes ?: emptyMap(),
                memberDelays = g.memberDelays ?: emptyMap()
            )
        }
    }.getOrDefault(emptyList())

    fun connections(): List<Connection> = runCatching {
        RuntimeApi.connections().map { c ->
            Connection(
                id = c.id,
                host = c.host,
                network = c.network,
                rule = c.rule,
                chains = c.chains,
                upload = c.upload,
                download = c.download,
                start = c.start
            )
        }
    }.getOrDefault(emptyList())

    fun closeConnection(id: String) { RuntimeApi.closeConnection(id) }
    fun closeAllConnections() { RuntimeApi.closeAllConnections() }

    fun testDelay(id: Long): Long = runCatching { RuntimeApi.testDelay(id) }.getOrDefault(-1L)

    fun testAllDelays(): Map<Long, Long> = runCatching {
        RuntimeApi.testAllDelays().mapNotNull { (k, v) -> k.toLongOrNull()?.let { it to v } }.toMap()
    }.getOrDefault(emptyMap())

    fun testGroupDelays(group: String): Map<String, Long> = runCatching {
        RuntimeApi.testGroupDelay(group)
    }.getOrDefault(emptyMap())

    fun subscriptionDetails(): Map<String, SubscriptionDetail> = runCatching {
        RuntimeApi.details().mapValues { (_, d) ->
            SubscriptionDetail(
                source = d.source,
                upload = d.upload,
                download = d.download,
                total = d.total,
                expire = d.expire
            )
        }
    }.getOrDefault(emptyMap())

    fun traffic(): Pair<Long, Long>? = runCatching {
        val snap = RuntimeApi.sample()
        snap.upload to snap.download
    }.getOrNull()

    fun logs(): List<LogEntry> = runCatching {
        RuntimeApi.logs().map { LogEntry(it.time, it.level, it.message) }.asReversed()
    }.getOrDefault(emptyList())

    fun addFeed(id: String, input: String) {
        val trimmed = input.trim()
        if (trimmed.startsWith("https://", true) || trimmed.startsWith("http://", true)) {
            RuntimeApi.subscribe(RtFeed(id, trimmed))
        } else {
            RuntimeApi.importFeed(RtFeed(id, trimmed))
        }
    }
}
