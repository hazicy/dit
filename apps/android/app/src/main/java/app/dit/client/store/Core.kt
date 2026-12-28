package app.dit.client.store

import app.dit.client.model.Connection
import app.dit.client.model.LogEntry
import app.dit.client.model.Node
import app.dit.client.model.ProxyGroup
import app.dit.client.model.RuleItem
import app.dit.client.model.SubscriptionDetail
import mobile.Client
import mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject

object Core {
    private lateinit var client: Client

    fun open(root: String) {
        client = Mobile.open(root)
    }

    fun start(fd: Int, node: Long) = client.start(fd, node)
    fun stop() = client.stop()

    fun nodes(): List<Node> {
        val list = client.listNodes()
        return List(list.len().toInt()) { i ->
            val item = list.get(i.toLong())
            Node(item.id, item.name, item.subscription, item.protocol)
        }
    }

    fun remove(id: String) = client.remove(id)
    fun refresh(id: String) = client.refresh(id)
    fun routingMode(): String = client.routingMode()
    fun setRoutingMode(mode: String) = client.setRoutingMode(mode)
    fun autoUpdateHours(): Int = client.autoUpdateHours()
    fun setAutoUpdateHours(hours: Int) = client.setAutoUpdateHours(hours)
    fun mixedPort(): Int = client.mixedPort()
    fun setMixedPort(port: Int) = client.setMixedPort(port)
    fun allowLAN(): Boolean = runCatching { client.allowLAN() }.getOrDefault(false)
    fun setAllowLAN(enabled: Boolean) = client.setAllowLAN(enabled)
    fun kernelMemory(): Long = runCatching { client.kernelMemory() }.getOrDefault(0L)
    fun flushDNS() = client.flushDNS()
    fun updateProviders() = client.updateProviders()

    fun rules(): List<RuleItem> = runCatching {
        val arr = JSONArray(client.rulesJSON())
        List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            RuleItem(
                type = o.optString("type"),
                payload = o.optString("payload"),
                proxy = o.optString("proxy"),
                size = o.optInt("size", 0)
            )
        }
    }.getOrDefault(emptyList())
    fun selectedNode(): Long = client.selectedNode()
    fun setSelectedNode(id: Long) = client.setSelectedNode(id)
    fun selectProxy(name: String) = client.selectProxy(name)
    fun selectGroupProxy(group: String, name: String) = client.selectGroupProxy(group, name)
    fun unfixGroupProxy(group: String) = client.unfixGroupProxy(group)

    fun groups(): List<ProxyGroup> = runCatching {
        val arr = JSONArray(client.groupsJSON())
        List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            val p = o.optJSONArray("proxies") ?: JSONArray()
            val typesObj = o.optJSONObject("member_types")
            val delaysObj = o.optJSONObject("member_delays")
            val memberTypes = buildMap {
                typesObj?.keys()?.forEach { k -> put(k, typesObj.optString(k)) }
            }
            val memberDelays = buildMap {
                delaysObj?.keys()?.forEach { k -> put(k, delaysObj.optLong(k)) }
            }
            ProxyGroup(
                name = o.getString("name"),
                type = o.getString("type"),
                typeLabel = o.optString("type_label"),
                isSelectable = o.optBoolean("selectable", false),
                now = o.optString("now"),
                resolvedNow = o.optString("resolved_now"),
                fixed = o.optString("fixed"),
                proxies = List(p.length()) { j -> p.getString(j) },
                memberTypes = memberTypes,
                memberDelays = memberDelays
            )
        }
    }.getOrDefault(emptyList())

    fun connections(): List<Connection> = runCatching {
        val arr = JSONArray(client.connectionsJSON())
        List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            val chainsArr = o.optJSONArray("chains") ?: JSONArray()
            Connection(
                id = o.optString("id"),
                host = o.optString("host"),
                network = o.optString("network"),
                rule = o.optString("rule"),
                chains = List(chainsArr.length()) { j -> chainsArr.optString(j) },
                upload = o.optLong("upload"),
                download = o.optLong("download"),
                start = o.optLong("start")
            )
        }
    }.getOrDefault(emptyList())

    fun closeConnection(id: String) = client.closeConnection(id)
    fun closeAllConnections() = client.closeAllConnections()

    fun testDelay(id: Long): Long = runCatching { client.testDelay(id) }.getOrDefault(-1L)

    fun testAllDelays(): Map<Long, Long> = runCatching {
        val obj = JSONObject(client.testAllDelaysJSON())
        buildMap {
            obj.keys().forEach { k -> k.toLongOrNull()?.let { put(it, obj.getLong(k)) } }
        }
    }.getOrDefault(emptyMap())

    fun testGroupDelays(group: String): Map<String, Long> = runCatching {
        val obj = JSONObject(client.testGroupDelayJSON(group))
        buildMap {
            obj.keys().forEach { k -> put(k, obj.getLong(k)) }
        }
    }.getOrDefault(emptyMap())

    fun subscriptionDetails(): Map<String, SubscriptionDetail> = runCatching {
        val obj = JSONObject(client.subscriptionDetailsJSON())
        buildMap {
            obj.keys().forEach { k ->
                val d = obj.optJSONObject(k) ?: return@forEach
                put(
                    k,
                    SubscriptionDetail(
                        source = d.optString("source"),
                        upload = if (d.has("upload") && !d.isNull("upload")) d.optLong("upload") else null,
                        download = if (d.has("download") && !d.isNull("download")) d.optLong("download") else null,
                        total = if (d.has("total") && !d.isNull("total")) d.optLong("total") else null,
                        expire = if (d.has("expire") && !d.isNull("expire")) d.optLong("expire") else null
                    )
                )
            }
        }
    }.getOrDefault(emptyMap())

    fun traffic(): Pair<Long, Long>? = runCatching {
        val snap = client.traffic()
        snap.upload to snap.download
    }.getOrNull()

    fun logs(): List<LogEntry> = runCatching {
        val arr = JSONArray(client.logsJSON())
        List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            LogEntry(
                time = o.optString("time"),
                level = o.optString("level", "info"),
                message = o.optString("message")
            )
        }.asReversed()
    }.getOrDefault(emptyList())

    fun addFeed(id: String, input: String) {
        val trimmed = input.trim()
        if (trimmed.startsWith("https://", true) || trimmed.startsWith("http://", true)) {
            client.subscribe(id, trimmed)
        } else {
            client.add(id, trimmed)
        }
    }
}
