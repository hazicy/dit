package app.dit.client.ui

import android.Manifest
import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.net.TrafficStats
import android.net.VpnService
import android.os.Build
import android.os.Process
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.AddCircle
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableLongStateOf
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import app.dit.client.Tunnel
import app.dit.client.model.NavTab
import app.dit.client.model.Node
import app.dit.client.model.ProxyGroup
import app.dit.client.model.RoutingMode
import app.dit.client.store.Core
import app.dit.client.store.TrafficMonitor
import app.dit.client.ui.screens.DashboardScreen
import app.dit.client.ui.screens.ProxiesScreen
import app.dit.client.ui.screens.SettingsScreen
import app.dit.client.ui.screens.SubscriptionsScreen
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

@Composable
fun MainScreen() {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val snackbarHostState = remember { SnackbarHostState() }
    val session by Tunnel.state.collectAsState()
    val active = session.node != 0L

    var currentTab by rememberSaveable { mutableStateOf(NavTab.Dashboard) }
    var nodes by remember { mutableStateOf(emptyList<Node>()) }
    var groups by remember { mutableStateOf(emptyList<ProxyGroup>()) }
    var selectedNodeId by rememberSaveable { mutableLongStateOf(Core.selectedNode()) }
    var routingMode by rememberSaveable { mutableStateOf(RoutingMode.fromKey(Core.routingMode())) }
    val delays = remember { mutableStateMapOf<Long, Long>() }
    var testingGroups by remember { mutableStateOf(setOf<String>()) }
    var isTestingAll by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf(false) }
    var errorMessage by remember { mutableStateOf<String?>(null) }
    val traffic = remember { TrafficMonitor() }

    fun showToast(message: String) {
        scope.launch {
            snackbarHostState.currentSnackbarData?.dismiss()
            snackbarHostState.showSnackbar(message)
        }
    }

    fun copyMixedAddress() {
        val clipboard = context.getSystemService(ClipboardManager::class.java)
        clipboard?.setPrimaryClip(ClipData.newPlainText("dit", Core.MIXED_PROXY_ADDRESS))
        showToast("已复制 ${Core.MIXED_PROXY_ADDRESS}")
    }

    fun reload(action: suspend () -> Unit = {}, onDone: () -> Unit = {}) {
        if (busy) return
        busy = true
        scope.launch {
            try {
                withContext(Dispatchers.IO) {
                    action()
                    val loadedNodes = Core.nodes()
                    val loadedGroups = Core.groups()
                    nodes = loadedNodes
                    groups = loadedGroups
                }
                if (nodes.none { it.id == selectedNodeId }) {
                    selectedNodeId = nodes.firstOrNull()?.id ?: 0L
                }
                onDone()
            } catch (e: Exception) {
                errorMessage = e.message ?: "操作失败"
            } finally {
                busy = false
            }
        }
    }

    LaunchedEffect(Unit) { reload() }
    LaunchedEffect(selectedNodeId) {
        if (selectedNodeId > 0L) withContext(Dispatchers.IO) { Core.setSelectedNode(selectedNodeId) }
    }
    LaunchedEffect(session.error) {
        session.error?.let { errorMessage = it }
    }
    LaunchedEffect(session.ready) {
        if (session.ready) {
            traffic.reset()
            while (isActive) {
                val coreSample = withContext(Dispatchers.IO) { Core.traffic() }
                if (coreSample != null) {
                    traffic.record(upload = coreSample.first, download = coreSample.second)
                } else {
                    val rx = TrafficStats.getUidRxBytes(Process.myUid()).coerceAtLeast(0L)
                    val tx = TrafficStats.getUidTxBytes(Process.myUid()).coerceAtLeast(0L)
                    traffic.record(upload = tx, download = rx)
                }
                delay(1000)
            }
        } else {
            traffic.clear()
        }
    }

    BackHandler(currentTab != NavTab.Dashboard) { currentTab = NavTab.Dashboard }

    fun startVpn() {
        val targetNode = selectedNodeId.takeIf { it > 0L } ?: nodes.firstOrNull()?.id ?: 0L
        if (targetNode > 0L) {
            context.startForegroundService(Intent(context, Tunnel::class.java).putExtra("node", targetNode))
        }
    }

    val vpnPermission = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        if (it.resultCode == Activity.RESULT_OK) startVpn() else errorMessage = "未获 VPN 授权"
    }

    fun prepareVpn() {
        val intent = VpnService.prepare(context)
        if (intent == null) startVpn() else vpnPermission.launch(intent)
    }

    val notificationPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {
        prepareVpn()
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        bottomBar = {
            NavigationBar {
                NavTab.entries.forEach { tab ->
                    val icon = when (tab) {
                        NavTab.Dashboard -> Icons.Default.Home
                        NavTab.Proxies -> Icons.AutoMirrored.Filled.List
                        NavTab.Subscriptions -> Icons.Default.AddCircle
                        NavTab.Settings -> Icons.Default.Settings
                    }
                    NavigationBarItem(
                        selected = currentTab == tab,
                        onClick = { currentTab = tab },
                        icon = { Icon(icon, contentDescription = tab.label) },
                        label = { Text(tab.label) }
                    )
                }
            }
        }
    ) { inset ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(inset)
                .imePadding()
        ) {
            when (currentTab) {
                NavTab.Dashboard -> DashboardScreen(
                    session = session,
                    traffic = traffic,
                    routingMode = routingMode,
                    nodeCount = nodes.size,
                    groupCount = groups.size,
                    busy = busy,
                    onToggleConnection = {
                        when {
                            active -> context.startService(Intent(context, Tunnel::class.java).setAction("STOP"))
                            nodes.isEmpty() -> currentTab = NavTab.Subscriptions
                            Build.VERSION.SDK_INT >= 33 -> notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
                            else -> prepareVpn()
                        }
                    },
                    onSelectMode = { mode ->
                        scope.launch {
                            runCatching { withContext(Dispatchers.IO) { Core.setRoutingMode(mode.key) } }
                                .onSuccess { routingMode = mode }
                                .onFailure { errorMessage = it.message ?: "切换模式失败" }
                        }
                    },
                    onOpenProxies = { currentTab = NavTab.Proxies },
                    onCopyPort = { copyMixedAddress() }
                )

                NavTab.Proxies -> ProxiesScreen(
                    groups = groups,
                    nodes = nodes,
                    delays = delays,
                    testingGroups = testingGroups,
                    isTestingAll = isTestingAll,
                    onSelectProxy = { group, proxy ->
                        scope.launch {
                            runCatching {
                                withContext(Dispatchers.IO) {
                                    Core.selectGroupProxy(group, proxy)
                                    groups = Core.groups()
                                }
                            }.onSuccess {
                                nodes.find { it.name == proxy }?.let { selectedNodeId = it.id }
                                showToast("已切换 $group → $proxy")
                            }.onFailure {
                                errorMessage = it.message ?: "切换节点失败"
                            }
                        }
                    },
                    onTestAll = {
                        if (isTestingAll) return@ProxiesScreen
                        isTestingAll = true
                        scope.launch {
                            try {
                                val res = withContext(Dispatchers.IO) { Core.testAllDelays() }
                                delays.putAll(res)
                                groups = withContext(Dispatchers.IO) { Core.groups() }
                                showToast("全部节点测速完成")
                            } finally {
                                isTestingAll = false
                            }
                        }
                    },
                    onTestGroup = { group ->
                        if (testingGroups.contains(group.name)) return@ProxiesScreen
                        testingGroups = testingGroups + group.name
                        scope.launch {
                            try {
                                val ids = group.proxies.mapNotNull { name -> nodes.find { it.name == name }?.id }
                                for (id in ids) {
                                    delays[id] = withContext(Dispatchers.IO) { Core.testDelay(id) }
                                }
                                groups = withContext(Dispatchers.IO) { Core.groups() }
                            } finally {
                                testingGroups = testingGroups - group.name
                            }
                        }
                    },
                    onTestNode = { id ->
                        scope.launch {
                            delays[id] = withContext(Dispatchers.IO) { Core.testDelay(id) }
                        }
                    }
                )

                NavTab.Subscriptions -> SubscriptionsScreen(
                    nodes = nodes,
                    active = active,
                    busy = busy,
                    onAddFeed = { id, input ->
                        reload(
                            action = { Core.addFeed(id, input) },
                            onDone = { showToast("已添加订阅「$id」") }
                        )
                    },
                    onRefreshFeed = { id ->
                        reload(
                            action = { Core.refresh(id) },
                            onDone = { showToast("已更新「$id」") }
                        )
                    },
                    onRefreshAll = {
                        val ids = nodes.map { it.feed }.distinct()
                        if (ids.isEmpty()) return@SubscriptionsScreen
                        reload(
                            action = { ids.forEach { Core.refresh(it) } },
                            onDone = { showToast("已更新全部 ${ids.size} 个订阅") }
                        )
                    },
                    onRemoveFeed = { id ->
                        reload(
                            action = { Core.remove(id) },
                            onDone = { showToast("已删除「$id」") }
                        )
                    }
                )

                NavTab.Settings -> SettingsScreen(
                    onCopyMixedAddress = { copyMixedAddress() }
                )
            }
        }
    }

    errorMessage?.let { msg ->
        AlertDialog(
            onDismissRequest = { errorMessage = null },
            title = { Text("错误") },
            text = { Text(msg) },
            confirmButton = {
                TextButton(onClick = { errorMessage = null }) { Text("确定") }
            }
        )
    }
}
