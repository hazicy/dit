package app.dit.client

import android.app.Application
import mobile.Client
import mobile.Mobile

class Dit : Application() {
    override fun onCreate() {
        super.onCreate()
        Core.open(filesDir.absolutePath)
    }
}

data class Node(val id: Long, val name: String, val feed: String, val protocol: String)
data class ProxyGroup(val name: String, val type: String, val now: String, val proxies: List<String>)

object Core {
    private lateinit var client: Client

    fun open(root: String) { client = Mobile.open(root) }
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
    fun selectedNode(): Long = client.selectedNode()
    fun setSelectedNode(id: Long) = client.setSelectedNode(id)
    fun selectProxy(name: String) = client.selectProxy(name)
    fun selectGroupProxy(group: String, name: String) = client.selectGroupProxy(group, name)
    fun groups(): List<ProxyGroup> = runCatching {
        val arr = org.json.JSONArray(client.groupsJSON())
        List(arr.length()) { i ->
            val o = arr.getJSONObject(i)
            val p = o.getJSONArray("proxies")
            ProxyGroup(
                o.getString("name"),
                o.getString("type"),
                o.optString("now"),
                List(p.length()) { j -> p.getString(j) }
            )
        }
    }.getOrDefault(emptyList())
    fun testDelay(id: Long): Long = runCatching { client.testDelay(id) }.getOrDefault(-1L)
    fun testAllDelays(): Map<Long, Long> = runCatching {
        val obj = org.json.JSONObject(client.testAllDelaysJSON())
        buildMap {
            obj.keys().forEach { k -> k.toLongOrNull()?.let { put(it, obj.getLong(k)) } }
        }
    }.getOrDefault(emptyMap())
    fun addFeed(id: String, input: String) {
        if (input.startsWith("https://", true) || input.startsWith("http://", true)) client.subscribe(id, input)
        else client.add(id, input)
    }
}
