package app.dit.client.ui

import android.Manifest
import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.PackageManager
import android.net.TrafficStats
import android.net.VpnService
import android.os.Build
import android.os.Process
import android.provider.Settings
import androidx.core.content.ContextCompat
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import com.composables.icons.lucide.Activity
import com.composables.icons.lucide.Globe
import com.composables.icons.lucide.House
import com.composables.icons.lucide.Library
import com.composables.icons.lucide.Lucide
import com.composables.icons.lucide.Settings
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import app.dit.client.Tunnel
import app.dit.client.model.NavTab
import app.dit.client.store.Core
import app.dit.client.store.DitStore
import app.dit.client.ui.screens.ConnectionsScreen
import app.dit.client.ui.screens.DashboardScreen
import app.dit.client.ui.screens.LogsScreen
import app.dit.client.ui.screens.ProxiesScreen
import app.dit.client.ui.screens.RulesScreen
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
    var showingLogs by rememberSaveable { mutableStateOf(false) }
    var showingRules by rememberSaveable { mutableStateOf(false) }
    val showToast: (String) -> Unit = { msg ->
        scope.launch {
            snackbarHostState.currentSnackbarData?.dismiss()
            snackbarHostState.showSnackbar(msg)
        }
    }
    val store = remember { DitStore(scope = scope, onToast = showToast) }

    fun copyText(text: String, toast: String) {
        val clipboard = context.getSystemService(ClipboardManager::class.java)
        clipboard?.setPrimaryClip(ClipData.newPlainText("dit", text))
        showToast(toast)
    }

    LaunchedEffect(Unit) { store.reload() }
    LaunchedEffect(session.error) { session.error?.let { store.errorMessage = it } }
    LaunchedEffect(session.ready) {
        if (session.ready) {
            store.traffic.reset()
            while (isActive) {
                val coreSample = withContext(Dispatchers.IO) { Core.traffic() }
                if (coreSample != null) {
                    store.traffic.record(upload = coreSample.first, download = coreSample.second)
                } else {
                    val rx = TrafficStats.getUidRxBytes(Process.myUid()).coerceAtLeast(0L)
                    val tx = TrafficStats.getUidTxBytes(Process.myUid()).coerceAtLeast(0L)
                    store.traffic.record(upload = tx, download = rx)
                    delay(1000)
                }
            }
        } else {
            store.traffic.clear()
        }
    }

    BackHandler(showingLogs || showingRules) {
        showingLogs = false
        showingRules = false
    }
    BackHandler(!showingLogs && !showingRules && currentTab != NavTab.Dashboard) { currentTab = NavTab.Dashboard }

    fun startVpn() {
        val targetNode = store.selectedNodeId.takeIf { it > 0L } ?: store.nodes.firstOrNull()?.id ?: 0L
        if (targetNode > 0L) {
            context.startForegroundService(Intent(context, Tunnel::class.java).putExtra("node", targetNode))
        }
    }

    val vpnPermission = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        if (it.resultCode == Activity.RESULT_OK) startVpn() else store.errorMessage = "未获 VPN 授权"
    }

    fun prepareVpn() {
        val intent = VpnService.prepare(context)
        if (intent == null) startVpn() else vpnPermission.launch(intent)
    }

    val notificationPermission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        if (!granted) {
            scope.launch {
                snackbarHostState.currentSnackbarData?.dismiss()
                val res = snackbarHostState.showSnackbar(
                    message = "未开启通知权限，后台 VPN 可能被系统清理",
                    actionLabel = "去设置"
                )
                if (res == SnackbarResult.ActionPerformed) {
                    val intent = Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).apply {
                        putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName)
                    }
                    runCatching { context.startActivity(intent) }
                }
            }
        }
        prepareVpn()
    }

    Scaffold(
        snackbarHost = { SnackbarHost(snackbarHostState) },
        bottomBar = {
            if (!showingLogs && !showingRules) {
                NavigationBar {
                    NavTab.entries.forEach { tab ->
                        val icon = when (tab) {
                            NavTab.Dashboard -> Lucide.House
                            NavTab.Proxies -> Lucide.Globe
                            NavTab.Connections -> Lucide.Activity
                            NavTab.Subscriptions -> Lucide.Library
                            NavTab.Settings -> Lucide.Settings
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
        }
    ) { inset ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(inset)
                .imePadding()
        ) {
            if (showingLogs) {
                LogsScreen(
                    logs = store.logs,
                    onBack = { showingLogs = false },
                    onRefresh = store::reloadLogs,
                    onCopyLogs = { text, count -> copyText(text, "已复制 $count 条日志") }
                )
            } else if (showingRules) {
                RulesScreen(
                    rules = store.rules,
                    onBack = { showingRules = false },
                    onToggle = store::toggleRule,
                    onRefresh = store::reloadRules
                )
            } else when (currentTab) {
                NavTab.Dashboard -> DashboardScreen(
                    session = session,
                    traffic = store.traffic,
                    routingMode = store.routingMode,
                    nodeCount = store.nodes.size,
                    busy = store.busy,
                    onToggleConnection = {
                        when {
                            active -> context.startService(Intent(context, Tunnel::class.java).setAction("STOP"))
                            store.nodes.isEmpty() -> currentTab = NavTab.Subscriptions
                            Build.VERSION.SDK_INT >= 33 &&
                                ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED ->
                                notificationPermission.launch(Manifest.permission.POST_NOTIFICATIONS)
                            else -> prepareVpn()
                        }
                    },
                    onSelectMode = store::updateRoutingMode
                )

                NavTab.Proxies -> ProxiesScreen(
                    groups = store.groups,
                    nodes = store.nodes,
                    delays = store.delays,
                    testingGroups = store.testingGroups,
                    isTestingAll = store.isTestingAll,
                    onSelectProxy = store::selectGroupProxy,
                    onUnfixGroup = store::unfixGroupProxy,
                    onTestAll = store::testAllDelays,
                    onTestGroup = store::testGroupDelays,
                    onTestNode = store::testNodeDelay,
                    onOpenSubscriptions = { currentTab = NavTab.Subscriptions }
                )

                NavTab.Connections -> ConnectionsScreen(
                    connections = store.connections,
                    isConnected = session.ready,
                    onRefresh = store::reloadConnections,
                    onCloseConnection = store::closeConnection,
                    onCloseAll = store::closeAllConnections
                )

                NavTab.Subscriptions -> SubscriptionsScreen(
                    nodes = store.nodes,
                    details = store.subscriptionDetails,
                    active = active,
                    busy = store.busy,
                    onSaveFeed = store::addOrUpdateFeed,
                    onRefreshFeed = store::refreshFeed,
                    onRefreshAll = store::refreshAllFeeds,
                    onCopyUrl = { url -> copyText(url, "已复制订阅地址") },
                    onRemoveFeed = store::removeFeed
                )

                NavTab.Settings -> SettingsScreen(
                    mixedPort = store.mixedPort,
                    allowLAN = store.allowLAN,
                    kernelMemory = store.kernelMemory,
                    onSaveMixedPort = store::updateMixedPort,
                    onCopyMixedAddress = { copyText(store.mixedProxyAddress, "已复制 ${store.mixedProxyAddress}") },
                    onToggleAllowLAN = store::updateAllowLAN,
                    onFlushDNS = store::flushDNS,
                    onOpenRules = { showingRules = true },
                    onOpenLogs = { showingLogs = true },
                    onRefreshKernel = store::reloadKernelMemory
                )
            }
        }
    }

    store.errorMessage?.let { msg ->
        AlertDialog(
            onDismissRequest = { store.errorMessage = null },
            title = { Text("错误") },
            text = { Text(msg) },
            confirmButton = {
                TextButton(onClick = { store.errorMessage = null }) { Text("确定") }
            }
        )
    }
}
