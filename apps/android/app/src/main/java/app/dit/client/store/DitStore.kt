package app.dit.client.store

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import app.dit.client.model.Connection
import app.dit.client.model.LogEntry
import app.dit.client.model.Node
import app.dit.client.model.ProxyGroup
import app.dit.client.model.RoutingMode
import app.dit.client.model.RuleItem
import app.dit.client.model.SubscriptionDetail
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class DitStore(
    private val scope: CoroutineScope,
    private val onToast: (String) -> Unit
) {
    var nodes by mutableStateOf(emptyList<Node>())
        private set
    private var profileState by mutableStateOf(RtProfileState("", "", 0L, emptyList()))
    val activeProfile: String get() = profileState.activeID
    val profiles: List<Pair<String, String>> get() = profileState.profiles.map { it.id to it.name }
    val activeNodes: List<Node> get() = if (activeProfile.isEmpty()) nodes else nodes.filter { it.feed == profileState.activeSubscription }
    var groups by mutableStateOf(emptyList<ProxyGroup>())
        private set
    var connections by mutableStateOf(emptyList<Connection>())
        private set
    var subscriptionDetails by mutableStateOf(emptyMap<String, SubscriptionDetail>())
        private set
    var logs by mutableStateOf(emptyList<LogEntry>())
        private set
    var rules by mutableStateOf(emptyList<RuleItem>())
        private set
    var kernelMemory by mutableLongStateOf(0L)
        private set
    var allowLAN by mutableStateOf(Core.allowLAN())
        private set
    var selectedNodeId by mutableLongStateOf(Core.selectedNode())
        private set
    var routingMode by mutableStateOf(RoutingMode.fromKey(Core.routingMode()))
        private set
    var mixedPort by mutableIntStateOf(Core.mixedPort())
        private set
    val mixedProxyAddress: String get() = "http://127.0.0.1:$mixedPort"
    val delays = mutableStateMapOf<Long, Long>()
    var testingGroups by mutableStateOf(setOf<String>())
        private set
    var isTestingAll by mutableStateOf(false)
        private set
    var busy by mutableStateOf(false)
        private set
    var errorMessage by mutableStateOf<String?>(null)

    val traffic = TrafficMonitor()

    fun reload(action: suspend () -> Unit = {}, onDone: () -> Unit = {}) {
        if (busy) return
        busy = true
        scope.launch {
            try {
                val (loadedNodes, loadedGroups, loadedDetails) = withContext(Dispatchers.IO) {
                    action()
                    Triple(Core.nodes(), Core.groups(), Core.subscriptionDetails())
                }
                val (profile, selected) = withContext(Dispatchers.IO) {
                    RuntimeApi.profiles() to Core.selectedNode()
                }
                if (profileState.revision != profile.revision) delays.clear()
                profileState = profile
                nodes = loadedNodes
                groups = loadedGroups
                subscriptionDetails = loadedDetails
                selectedNodeId = selected.takeIf { id -> activeNodes.any { it.id == id } }
                    ?: activeNodes.firstOrNull()?.id ?: 0L
                onDone()
            } catch (e: Exception) {
                errorMessage = e.message ?: "操作失败"
            } finally {
                busy = false
            }
        }
    }

    fun selectProfile(id: String) {
        if (busy || id == activeProfile) return
        reload(
            action = { RuntimeApi.selectProfile(id) },
            onDone = { onToast(if (id.isEmpty()) "已切换为自动配置" else "已启用档案「${profiles.firstOrNull { it.first == id }?.second ?: id}」") }
        )
    }

    fun setSelectedNode(id: Long) {
        if (busy || activeNodes.none { it.id == id }) return
        val revision = profileState.revision
        scope.launch {
            runCatching { withContext(Dispatchers.IO) { RuntimeApi.setSelectedNode(RtProfileNode(id, revision)) } }
                .onSuccess { if (!busy && revision == profileState.revision) selectedNodeId = id }
                .onFailure { if (revision == profileState.revision) errorMessage = it.message ?: "节点选择失败" }
        }
    }

    fun updateRoutingMode(mode: RoutingMode) {
        scope.launch {
            runCatching {
                withContext(Dispatchers.IO) {
                    Core.setRoutingMode(mode.key)
                    Core.groups()
                }
            }
                .onSuccess { updated ->
                    routingMode = mode
                    groups = updated
                }
                .onFailure { errorMessage = it.message ?: "切换模式失败" }
        }
    }

    fun setSubscriptionUpdateHours(id: String, hours: Int) {
        scope.launch {
            runCatching {
                withContext(Dispatchers.IO) {
                    Core.setSubscriptionUpdateHours(id, hours)
                    Core.subscriptionDetails()
                }
            }
                .onSuccess { updated ->
                    subscriptionDetails = updated
                    onToast(if (hours > 0) "已开启「$id」每 $hours 小时自动更新" else "已关闭「$id」自动更新")
                }
                .onFailure { errorMessage = it.message ?: "设置自动更新失败" }
        }
    }

    fun updateMixedPort(port: Int) {
        scope.launch {
            runCatching { withContext(Dispatchers.IO) { Core.setMixedPort(port) } }
                .onSuccess {
                    mixedPort = port
                    onToast("混合监听端口已更新为 $port")
                }
                .onFailure { errorMessage = it.message ?: "更新端口失败" }
        }
    }

    fun selectGroupProxy(group: String, proxy: String) {
        if (busy) return
        val revision = profileState.revision
        scope.launch {
            runCatching {
                withContext(Dispatchers.IO) {
                    RuntimeApi.selectGroupProxy(RtGroupProxy(group, proxy, revision))
                    Core.groups()
                }
            }.onSuccess { updated ->
                if (busy || revision != profileState.revision) return@onSuccess
                groups = updated
                activeNodes.find { it.name == proxy }?.let { setSelectedNode(it.id) }
                onToast("已切换 $group → $proxy")
            }.onFailure {
                if (!busy && revision == profileState.revision) errorMessage = it.message ?: "切换节点失败"
            }
        }
    }

    fun unfixGroupProxy(group: String) {
        if (busy) return
        val revision = profileState.revision
        scope.launch {
            runCatching {
                withContext(Dispatchers.IO) {
                    RuntimeApi.unfixGroupProxy(RtProfileGroup(group, revision))
                    Core.groups()
                }
            }.onSuccess { updated ->
                if (busy || revision != profileState.revision) return@onSuccess
                groups = updated
                onToast("已恢复 $group 自动选择")
            }.onFailure {
                if (!busy && revision == profileState.revision) errorMessage = it.message ?: "恢复自动失败"
            }
        }
    }

    fun reloadConnections() {
        scope.launch {
            connections = withContext(Dispatchers.IO) { Core.connections() }
        }
    }

    fun closeConnection(id: String) {
        scope.launch {
            runCatching {
                withContext(Dispatchers.IO) {
                    Core.closeConnection(id)
                    Core.connections()
                }
            }.onSuccess { updated ->
                connections = updated
            }.onFailure {
                errorMessage = it.message ?: "断开连接失败"
            }
        }
    }

    fun closeAllConnections() {
        scope.launch {
            runCatching {
                withContext(Dispatchers.IO) {
                    Core.closeAllConnections()
                    Core.connections()
                }
            }.onSuccess { updated ->
                connections = updated
                onToast("已断开全部连接")
            }.onFailure {
                errorMessage = it.message ?: "断开全部连接失败"
            }
        }
    }

    fun toggleRule(rule: RuleItem) {
        scope.launch {
            val change = RtRuleChange(rule.index, rule.generation, !rule.disabled)
            runCatching { withContext(Dispatchers.IO) { RuntimeApi.setRule(change) } }
                .onFailure { onToast(it.message ?: "规则更新失败") }
            reloadRules()
        }
    }

    fun reloadRules() {
        scope.launch {
            rules = withContext(Dispatchers.IO) { Core.rules() }
        }
    }

    fun reloadKernelMemory() {
        scope.launch {
            kernelMemory = withContext(Dispatchers.IO) { Core.kernelMemory() }
            allowLAN = withContext(Dispatchers.IO) { Core.allowLAN() }
        }
    }

    fun updateAllowLAN(enabled: Boolean) {
        allowLAN = enabled
        scope.launch {
            runCatching {
                withContext(Dispatchers.IO) { Core.setAllowLAN(enabled) }
            }.onSuccess {
                onToast(if (enabled) "已开启局域网共享" else "已关闭局域网共享")
            }.onFailure {
                allowLAN = withContext(Dispatchers.IO) { Core.allowLAN() }
                errorMessage = it.message ?: "更新局域网共享失败"
            }
        }
    }

    fun flushDNS() {
        scope.launch {
            runCatching {
                withContext(Dispatchers.IO) { Core.flushDNS() }
            }.onSuccess {
                onToast("已清空 DNS 与 FakeIP 缓存")
            }.onFailure {
                errorMessage = it.message ?: "清空 DNS 缓存失败"
            }
        }
    }

    fun testAllDelays() {
        if (busy || isTestingAll) return
        val revision = profileState.revision
        isTestingAll = true
        scope.launch {
            try {
                val (res, updatedGroups) = withContext(Dispatchers.IO) {
                    Core.testAllDelays() to Core.groups()
                }
                if (busy || revision != profileState.revision) return@launch
                delays.putAll(res)
                groups = updatedGroups
                onToast("全部节点测速完成")
            } finally {
                isTestingAll = false
            }
        }
    }

    fun testGroupDelays(group: ProxyGroup) {
        if (busy || testingGroups.contains(group.name)) return
        val revision = profileState.revision
        testingGroups = testingGroups + group.name
        scope.launch {
            try {
                val (res, updatedGroups) = withContext(Dispatchers.IO) {
                    Core.testGroupDelays(group.name) to Core.groups()
                }
                if (busy || revision != profileState.revision) return@launch
                val byName = activeNodes.associateBy { it.name }
                res.forEach { (name, ms) ->
                    byName[name]?.let { delays[it.id] = ms }
                }
                groups = updatedGroups
            } finally {
                testingGroups = testingGroups - group.name
            }
        }
    }

    fun testNodeDelay(id: Long) {
        if (busy) return
        val revision = profileState.revision
        scope.launch {
            val delay = withContext(Dispatchers.IO) { Core.testDelay(id) }
            if (!busy && revision == profileState.revision) delays[id] = delay
        }
    }

    fun addOrUpdateFeed(id: String, input: String) {
        reload(
            action = { Core.addFeed(id, input) },
            onDone = { onToast("已保存订阅「$id」") }
        )
    }

    fun refreshFeed(id: String) {
        reload(
            action = { Core.refresh(id) },
            onDone = { onToast("已更新「$id」") }
        )
    }

    fun refreshAllFeeds() {
        val ids = nodes.map { it.feed }.distinct()
        if (ids.isEmpty()) return
        reload(
            action = { ids.forEach { Core.refresh(it) } },
            onDone = { onToast("已更新全部 ${ids.size} 个订阅") }
        )
    }

    fun removeFeed(id: String) {
        reload(
            action = { Core.remove(id) },
            onDone = { onToast("已删除「$id」") }
        )
    }

    fun reloadLogs() {
        scope.launch {
            logs = withContext(Dispatchers.IO) { Core.logs() }
        }
    }
}
