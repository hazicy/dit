package app.dit.client

import android.Manifest
import android.content.Intent
import android.net.TrafficStats
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Process
import android.os.SystemClock
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.automirrored.filled.ArrowForward
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.*
import java.util.Locale

class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        setContent {
            val dark = isSystemInDarkTheme()
            val colors = when {
                Build.VERSION.SDK_INT >= 31 && dark -> dynamicDarkColorScheme(this)
                Build.VERSION.SDK_INT >= 31 -> dynamicLightColorScheme(this)
                dark -> darkColorScheme(primary = Color(0xFF73DACA))
                else -> lightColorScheme(primary = Color(0xFF006B60))
            }
            MaterialTheme(colorScheme = colors) { Home() }
        }
    }
}

@Composable
private fun Home() {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val session by Tunnel.state.collectAsState()
    val active = session.node != 0L
    var page by rememberSaveable { mutableIntStateOf(0) }
    var nodes by remember { mutableStateOf(emptyList<Node>()) }
    var selected by rememberSaveable { mutableLongStateOf(Core.selectedNode()) }
    var mode by rememberSaveable { mutableStateOf(Core.routingMode()) }
    val delays = remember { mutableStateMapOf<Long, Long>() }
    var busy by remember { mutableStateOf(false) }
    var message by remember { mutableStateOf<String?>(null) }
    var identity by rememberSaveable { mutableStateOf("") }
    var source by remember { mutableStateOf("") }
    var pendingDelete by remember { mutableStateOf<String?>(null) }
    var filter by rememberSaveable { mutableStateOf("") }
    val current = nodes.find { it.id == if (active) session.node else selected }
    val pages = listOf("连接","节点","订阅")
    val icons = listOf(Icons.Default.Home,Icons.AutoMirrored.Filled.List,Icons.Default.AddCircle)
    fun reload(clear: Boolean = false, action: () -> Unit = {}) {
        if (busy) return
        busy = true
        message = null
        scope.launch {
            try {
                nodes = withContext(Dispatchers.IO) { action(); Core.nodes() }
                if (nodes.none { it.id == selected }) selected = nodes.firstOrNull()?.id ?: 0
                if (clear) { identity = ""; source = ""; page = 1 }
            } catch (e: Exception) { message = e.message ?: "操作失败" }
            finally { busy = false }
        }
    }
    LaunchedEffect(Unit) { reload() }
    LaunchedEffect(selected) { if (selected > 0) withContext(Dispatchers.IO) { Core.setSelectedNode(selected) } }
    LaunchedEffect(session) { message = session.error }
    BackHandler(page != 0) { page = 0 }
    fun start() {
        if (selected != 0L) context.startForegroundService(Intent(context,Tunnel::class.java).putExtra("node",selected))
    }
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        if (it.resultCode == android.app.Activity.RESULT_OK) start() else message = "未获 VPN 授权"
    }
    fun prepare() {
        val prompt = VpnService.prepare(context)
        if (prompt == null) start() else permission.launch(prompt)
    }
    val notifications = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { prepare() }
    Scaffold(bottomBar = {
        NavigationBar {
            pages.forEachIndexed { i, label ->
                NavigationBarItem(selected = page == i, onClick = { page = i },
                    icon = { Icon(icons[i],null) }, label = { Text(label) })
            }
        }
    }) { inset ->
        LazyColumn(Modifier.fillMaxSize().padding(inset).imePadding(),
            contentPadding = PaddingValues(20.dp),verticalArrangement = Arrangement.spacedBy(16.dp)) {
            item {
                Text("dit",style = MaterialTheme.typography.labelLarge,color = MaterialTheme.colorScheme.primary)
                Text(if (page == 0) "概览" else pages[page],style = MaterialTheme.typography.headlineLarge)
            }
            if (busy) item { LinearProgressIndicator(Modifier.fillMaxWidth()) }
            message?.let { text -> item { Text(text,color = MaterialTheme.colorScheme.error) } }
            when (page) {
                0 -> {
                    item {
                        Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.primaryContainer),
                            shape = MaterialTheme.shapes.extraLarge) {
                            Column(Modifier.fillMaxWidth().padding(24.dp),verticalArrangement = Arrangement.spacedBy(12.dp)) {
                                Text("VPN",style = MaterialTheme.typography.labelLarge)
                                Text(when { session.stopping -> "正在断开…"; session.ready -> "隧道已建立"; active -> "连接中…"; else -> "未连接" },
                                    style = MaterialTheme.typography.headlineMedium)
                                Text(current?.name ?: "导入订阅后即可连接", maxLines = 2)
                                Button(modifier = Modifier.fillMaxWidth().height(52.dp), enabled = !busy && !session.stopping,
                                    onClick = {
                                        message = null
                                        when {
                                            active -> context.startService(Intent(context,Tunnel::class.java).setAction("STOP"))
                                            current == null -> page = 2
                                            Build.VERSION.SDK_INT >= 33 -> notifications.launch(Manifest.permission.POST_NOTIFICATIONS)
                                            else -> prepare()
                                        }
                                    }) { Text(if (active) "断开连接" else if (current == null) "添加订阅" else "连接 VPN") }
                            }
                        }
                    }
                    item { Rates(session.ready) }
                    item {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            listOf("rule" to "规则", "global" to "全局", "direct" to "直连").forEach { (key, label) ->
                                FilterChip(
                                    selected = mode == key,
                                    enabled = !busy,
                                    onClick = {
                                        scope.launch {
                                            withContext(Dispatchers.IO) { Core.setRoutingMode(key) }
                                            mode = key
                                        }
                                    },
                                    label = { Text(label) }
                                )
                            }
                        }
                    }
                    item {
                        OutlinedCard(onClick = { page = 1 }) {
                            ListItem(headlineContent = { Text(current?.name ?: "选择节点") },
                                supportingContent = { Text(current?.let { it.feed + " · " + it.protocol.uppercase() } ?: "暂无节点") },
                                trailingContent = { Icon(Icons.AutoMirrored.Filled.ArrowForward,null) })
                        }
                    }
                    item { Text("连接后，除 dit 外的应用流量将进入 VPN。隧道已建立不代表远端节点可用。",style = MaterialTheme.typography.bodySmall) }
                }
                1 -> {
                    item {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            FilterChip(
                                selected = selected == 0L,
                                onClick = {
                                    selected = 0L
                                    scope.launch { withContext(Dispatchers.IO) { Core.selectProxy("AUTO") } }
                                },
                                label = { Text("AUTO 自动选择") }
                            )
                            OutlinedButton(onClick = {
                                scope.launch {
                                    val res = withContext(Dispatchers.IO) { Core.testAllDelays() }
                                    delays.clear()
                                    delays.putAll(res)
                                }
                            }) { Text("⚡ 一键测速") }
                        }
                    }
                    item {
                        OutlinedTextField(filter,{ filter = it },Modifier.fillMaxWidth(),singleLine = true,
                            leadingIcon = { Icon(Icons.Default.Search,null) },label = { Text("搜索节点或订阅") })
                    }
                    if (nodes.isEmpty()) item { TextButton(onClick = { page = 2 }) { Text("添加订阅") } }
                    items(nodes.filter { it.name.contains(filter,true) || it.feed.contains(filter,true) ||
                            it.protocol.contains(filter,true) },key = { it.id }) { node ->
                        Card(onClick = {
                            selected = node.id
                            scope.launch { withContext(Dispatchers.IO) { Core.selectProxy("node-${node.id}") } }
                        }, enabled = !busy) {
                            ListItem(
                                headlineContent = { Text(node.name) },
                                supportingContent = {
                                    val ms = delays[node.id]
                                    val suffix = when {
                                        ms == null -> ""
                                        ms > 0 -> " · ${ms} ms"
                                        else -> " · 超时"
                                    }
                                    Text(node.feed + " · " + node.protocol.uppercase() + suffix)
                                },
                                trailingContent = {
                                    Row {
                                        TextButton(onClick = {
                                            scope.launch {
                                                delays[node.id] = withContext(Dispatchers.IO) { Core.testDelay(node.id) }
                                            }
                                        }) { Text("测速") }
                                        RadioButton(selected == node.id, null)
                                    }
                                }
                            )
                        }
                    }
                }
                else -> {
                    val editable = !active && !busy
                    if (active) item { Text("管理订阅前请先断开 VPN") }
                    nodes.groupBy { it.feed }.forEach { (feed, group) ->
                        item {
                            Card {
                                Column(Modifier.fillMaxWidth().padding(16.dp)) {
                                    Text(feed,style = MaterialTheme.typography.titleMedium)
                                    Text("${group.size} 个节点")
                                    Row {
                                        TextButton(enabled = editable,onClick = { reload { Core.refresh(feed) } }) { Text("更新") }
                                        TextButton(enabled = editable,onClick = { pendingDelete = feed }) { Text("删除") }
                                    }
                                }
                            }
                        }
                    }
                    item { Text("添加订阅",style = MaterialTheme.typography.titleLarge) }
                    item { OutlinedTextField(identity,{ identity = it.take(64) },Modifier.fillMaxWidth(),
                        enabled = editable,label = { Text("名称") },singleLine = true,
                        supportingText = { Text("小写英文字母、数字、连字符或下划线") }) }
                    item { OutlinedTextField(source,{ source = it },Modifier.fillMaxWidth(),enabled = editable,
                        label = { Text("HTTPS 地址、节点链接或 Base64") }, minLines = 3,maxLines = 6,
                        visualTransformation = PasswordVisualTransformation()) }
                    item {
                        Button(enabled = editable && identity.isNotBlank() && source.isNotBlank(),
                            modifier = Modifier.fillMaxWidth().height(52.dp),onClick = {
                                val id = identity.trim()
                                val text = source.trim()
                                if (nodes.any { it.feed == id }) message = "名称已存在"
                                else reload(true) { Core.addFeed(id,text) }
                            }) { Text("导入") }
                    }
                    item { Text("链接与凭据以明文存放在应用私有目录。仅 HTTPS 订阅支持更新。",style = MaterialTheme.typography.bodySmall) }
                }
            }
        }
    }
    pendingDelete?.let { feed ->
        AlertDialog(onDismissRequest = { pendingDelete = null },title = { Text("删除 $feed？") },
            text = { Text("此订阅下的节点也将删除。") },
            confirmButton = { TextButton(onClick = { pendingDelete = null; reload { Core.remove(feed) } }) { Text("删除") } },
            dismissButton = { TextButton(onClick = { pendingDelete = null }) { Text("取消") } })
    }
}

@Composable
private fun Rates(ready: Boolean) {
    var rates by remember(ready) { mutableStateOf(listOf("—","—")) }
    LaunchedEffect(ready) {
        if (!ready) return@LaunchedEffect
        fun sample() = listOf(TrafficStats.getUidRxBytes(Process.myUid()),TrafficStats.getUidTxBytes(Process.myUid()))
        var last = sample()
        var time = SystemClock.elapsedRealtime()
        while (isActive) {
            delay(1000)
            val now = sample()
            val tick = SystemClock.elapsedRealtime()
            rates = now.zip(last) { a,b ->
                if (a < 0 || b < 0) "—" else String.format(Locale.ROOT,"%.1f KiB/s",(a-b).coerceAtLeast(0)*1000.0/(tick-time)/1024)
            }
            time = tick
            last = now
        }
    }
    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        listOf("应用下载","应用上传").forEachIndexed { i, label ->
            Card(Modifier.weight(1f)) {
                Column(Modifier.padding(16.dp),verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(label,style = MaterialTheme.typography.labelMedium)
                    Text(rates[i],style = MaterialTheme.typography.titleMedium)
                }
            }
        }
    }
}

