package app.dit.client.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import app.dit.client.store.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.net.InetAddress
import java.text.DateFormat
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable
internal fun RuntimeSettingsSections(
    online: Boolean,
    onMemoryChanged: (Long) -> Unit = {}
) {
    val scope = rememberCoroutineScope()
    var runtime by remember { mutableStateOf<RtRuntime?>(null) }
    var status by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var testUrl by rememberSaveable { mutableStateOf("") }
    var dnsServers by rememberSaveable { mutableStateOf("") }
    var dnsQuery by rememberSaveable { mutableStateOf("") }
    var dnsResult by remember { mutableStateOf("") }

    suspend fun reload() {
        runCatching { withContext(Dispatchers.IO) { RuntimeApi.inspect() } }
            .onSuccess {
                runtime = it
                if (testUrl.isEmpty()) testUrl = it.testURL
            }
            .onFailure { runtime = null }
    }

    LaunchedEffect(online) { if (online) reload() else runtime = null }

    fun apply(patch: RtOverrides, okMsg: String) {
        if (busy) return
        scope.launch {
            busy = true
            status = ""
            runCatching { withContext(Dispatchers.IO) { RuntimeApi.apply(patch) } }
                .onSuccess {
                    runtime = it
                    testUrl = it.testURL
                    status = okMsg
                }
                .onFailure { status = it.message ?: "操作失败" }
            busy = false
        }
    }

    fun action(okMsg: String, work: suspend () -> Unit) {
        if (busy) return
        scope.launch {
            busy = true
            status = ""
            runCatching { withContext(Dispatchers.IO) { work() } }
                .onSuccess { status = okMsg }
                .onFailure { status = it.message ?: "操作失败" }
            busy = false
        }
    }

    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Text(
            "内核与性能",
            style = MaterialTheme.typography.titleSmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        if (status.isNotEmpty()) {
            Text(status, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.primary)
        }
        val r = runtime
        if (r == null) {
            Text(
                "连接代理后可调整内核参数、DNS 与维护选项",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
        } else {
            RuntimeSwitchRow("TCP 并发", r.tcp, !busy) { apply(RtOverrides(tcp = it), "TCP 并发已更新") }
            RuntimeSwitchRow("统一延迟", r.unified, !busy) { apply(RtOverrides(unified = it), "统一延迟已更新") }
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                listOf("debug", "info", "warning", "error", "silent").forEach { lvl ->
                    FilterChip(
                        selected = r.log == lvl,
                        onClick = { apply(RtOverrides(log = lvl), "日志等级已切换为 $lvl") },
                        label = { Text(lvl, style = MaterialTheme.typography.labelSmall) },
                        enabled = !busy
                    )
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(
                    value = testUrl,
                    onValueChange = { testUrl = it },
                    label = { Text("测速地址") },
                    singleLine = true,
                    modifier = Modifier.weight(1f)
                )
                OutlinedButton(enabled = !busy, onClick = { apply(RtOverrides(testURL = testUrl.trim()), "测速地址已保存") }) {
                    Text("保存")
                }
            }

            Spacer(Modifier.height(4.dp))
            Text(
                "DNS 与嗅探（${r.dnsMode} · ${r.servers} 上游）",
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            RuntimeSwitchRow("内置 DNS", r.dns, !busy) { apply(RtOverrides(dns = it), "内置 DNS 已更新") }
            RuntimeSwitchRow("DNS IPv6", r.ipv6, !busy) { apply(RtOverrides(ipv6 = it), "DNS IPv6 已更新") }
            RuntimeSwitchRow("FakeIP 模式", r.fake, !busy) { apply(RtOverrides(fake = it), "FakeIP 已更新") }
            RuntimeSwitchRow("域名嗅探", r.sniffer, !busy) { apply(RtOverrides(sniffer = it), "域名嗅探已更新") }
            RuntimeSwitchRow("覆盖目标地址", r.overrideDest, !busy) { apply(RtOverrides(overrideDest = it), "覆盖目标已更新") }

            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(
                    value = dnsServers,
                    onValueChange = { dnsServers = it },
                    label = { Text("自定义上游 DNS（逗号分隔）") },
                    singleLine = true,
                    modifier = Modifier.weight(1f)
                )
                OutlinedButton(enabled = !busy, onClick = {
                    val list = dnsServers.split(',').map { it.trim() }.filter { it.isNotEmpty() }
                    if (list.isNotEmpty()) apply(RtOverrides(servers = list), "上游 DNS 已更新")
                }) { Text("替换") }
            }

            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                OutlinedTextField(
                    value = dnsQuery,
                    onValueChange = { dnsQuery = it },
                    label = { Text("DNS 解析 / FakeIP 反查") },
                    singleLine = true,
                    modifier = Modifier.weight(1f)
                )
                OutlinedButton(enabled = !busy && dnsQuery.isNotBlank(), onClick = {
                    scope.launch {
                        dnsResult = "查询中…"
                        val q = dnsQuery.trim()
                        dnsResult = runCatching {
                            withContext(Dispatchers.IO) {
                                val isIp = q.all { it.isDigit() || it == '.' || it == ':' } &&
                                    runCatching { InetAddress.getByName(q).hostAddress == q }.getOrDefault(false)
                                if (isIp) RuntimeApi.reverse(q)
                                else RuntimeApi.resolve(q).joinToString("\n") { "${it.kind}  ${it.result} · ${it.millis} ms" }
                            }
                        }.getOrElse { it.message ?: "查询失败" }
                    }
                }) { Text("查询") }
            }
            if (dnsResult.isNotEmpty()) {
                Text(dnsResult, style = MaterialTheme.typography.bodySmall, fontFamily = FontFamily.Monospace)
            }

            Spacer(Modifier.height(4.dp))
            Text(
                "维护与数据库",
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                OutlinedButton(enabled = !busy, onClick = { action("已清空 FakeIP 映射") { RuntimeApi.clearFakeIP() } }) { Text("清 FakeIP") }
                OutlinedButton(enabled = !busy, onClick = {
                    action("已触发内存回收") {
                        val mem = RuntimeApi.freeMemory()
                        onMemoryChanged(mem)
                    }
                }) { Text("释放内存") }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                OutlinedButton(enabled = !busy, onClick = { action("GeoIP 已更新") { RuntimeApi.updateGeoIP() } }) { Text("更新 GeoIP") }
                OutlinedButton(enabled = !busy, onClick = { action("GeoSite 已更新") { RuntimeApi.updateGeoSite() } }) { Text("更新 GeoSite") }
            }
        }
    }
}

@Composable
private fun RuntimeSwitchRow(label: String, checked: Boolean, enabled: Boolean, onChange: (Boolean) -> Unit) {
    OutlinedCard(shape = RoundedCornerShape(14.dp), modifier = Modifier.fillMaxWidth()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            Text(label, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium)
            Switch(checked = checked, enabled = enabled, onCheckedChange = onChange)
        }
    }
}

@Composable
internal fun ProvidersDialog(onDismiss: () -> Unit) {
    val scope = rememberCoroutineScope()
    var providers by remember { mutableStateOf<List<RtProvider>>(emptyList()) }
    var status by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }

    suspend fun reload() {
        runCatching { withContext(Dispatchers.IO) { RuntimeApi.providers() } }
            .onSuccess { providers = it; status = "" }
            .onFailure { status = it.message ?: "加载失败" }
    }

    LaunchedEffect(Unit) { reload() }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("外部提供者") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (status.isNotEmpty()) Text(status, style = MaterialTheme.typography.bodySmall)
                if (providers.isEmpty() && status.isEmpty()) Text("暂无外部提供者", style = MaterialTheme.typography.bodySmall)
                LazyColumn(modifier = Modifier.heightIn(max = 360.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    items(providers) { p ->
                        OutlinedCard(shape = RoundedCornerShape(12.dp), modifier = Modifier.fillMaxWidth()) {
                            Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                Text(p.name, fontWeight = FontWeight.SemiBold)
                                Text("${p.kind} · ${p.vehicle} · ${p.count} 项", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                if (!p.lastError.isNullOrEmpty()) {
                                    Text(p.lastError, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
                                }
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    if (p.vehicle != "Inline") {
                                        OutlinedButton(enabled = !busy, onClick = {
                                            scope.launch {
                                                busy = true
                                                runCatching { withContext(Dispatchers.IO) { RuntimeApi.updateProvider(RtProviderRef(p.kind, p.name)) } }
                                                reload()
                                                busy = false
                                            }
                                        }) { Text("更新") }
                                    }
                                    if (p.kind == "Proxy") {
                                        OutlinedButton(enabled = !busy, onClick = {
                                            scope.launch {
                                                busy = true
                                                runCatching { withContext(Dispatchers.IO) { RuntimeApi.checkProvider(p.name) } }
                                                reload()
                                                busy = false
                                            }
                                        }) { Text("健康检查") }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text("关闭") } }
    )
}

@Composable
internal fun TrafficAnalyticsView() {
    var liveMode by rememberSaveable { mutableStateOf(true) }
    var period by rememberSaveable { mutableStateOf(SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())) }
    var dim by rememberSaveable { mutableStateOf("") }
    var summary by remember { mutableStateOf("等待实时流量采样…") }
    var entries by remember { mutableStateOf<List<RtUsage>>(emptyList()) }

    LaunchedEffect(liveMode, period) {
        if (liveMode) {
            summary = "等待实时流量采样…"
            while (isActive) {
                val res = runCatching { withContext(Dispatchers.IO) { RuntimeApi.live() } }
                res.onSuccess { live ->
                    summary = "实时速率  ↑ ${TrafficMonitor.formatBytes(live.rates.uploadRate.toDouble())}/s   ↓ ${TrafficMonitor.formatBytes(live.rates.downloadRate.toDouble())}/s"
                    entries = live.entries
                }.onFailure {
                    summary = it.message ?: "内核未运行"
                    entries = emptyList()
                    return@LaunchedEffect
                }
            }
        } else {
            summary = "历史统计（$period）"
            runCatching { withContext(Dispatchers.IO) { RuntimeApi.history(period) } }
                .onSuccess { entries = it }
                .onFailure { summary = it.message ?: "查询失败"; entries = emptyList() }
        }
    }

    val rows = remember(entries, dim) {
        val list = if (dim.isEmpty()) entries else entries.filter { it.dimension == dim }
        list.sortedByDescending { it.upload + it.download }
    }
    val maxBytes = remember(rows) { rows.maxOfOrNull { it.upload + it.download } ?: 0L }

    Column(modifier = Modifier.fillMaxSize().padding(horizontal = 20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            val today = remember { SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date()) }
            val month = remember { SimpleDateFormat("yyyy-MM", Locale.US).format(Date()) }
            FilterChip(selected = liveMode, onClick = { liveMode = true }, label = { Text("实时") })
            FilterChip(selected = !liveMode && period == today, onClick = { liveMode = false; period = today }, label = { Text("今日") })
            FilterChip(selected = !liveMode && period == month, onClick = { liveMode = false; period = month }, label = { Text("本月") })
        }
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf("" to "全部", "process" to "进程", "node" to "节点", "group" to "策略组").forEach { (k, label) ->
                FilterChip(selected = dim == k, onClick = { dim = k }, label = { Text(label, style = MaterialTheme.typography.labelSmall) })
            }
        }
        Text(summary, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (rows.isEmpty()) {
            Text("暂无流量记录", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else {
            LazyColumn(verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(bottom = 16.dp)) {
                items(rows) { u ->
                    val kind = when (u.dimension) { "total" -> "合计"; "node" -> "节点"; "group" -> "策略组"; else -> "进程" }
                    val ratio = if (maxBytes > 0L) ((u.upload + u.download).toFloat() / maxBytes.toFloat()).coerceIn(0f, 1f) else 0f
                    OutlinedCard(shape = RoundedCornerShape(10.dp), modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Surface(color = MaterialTheme.colorScheme.surfaceVariant, shape = RoundedCornerShape(4.dp)) {
                                    Text(kind, style = MaterialTheme.typography.labelSmall, modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp))
                                }
                                Text(u.name.ifEmpty { "全部流量" }, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f), maxLines = 1)
                                Text(
                                    "↑ ${TrafficMonitor.formatBytes(u.upload.toDouble())}  ↓ ${TrafficMonitor.formatBytes(u.download.toDouble())}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            LinearProgressIndicator(progress = { ratio }, modifier = Modifier.fillMaxWidth().height(3.dp))
                        }
                    }
                }
            }
        }
    }
}

@Composable
internal fun HealthDialog(onDismiss: () -> Unit) {
    var nodes by remember { mutableStateOf<List<RtHealth>>(emptyList()) }
    var error by remember { mutableStateOf("") }

    LaunchedEffect(Unit) {
        runCatching { withContext(Dispatchers.IO) { RuntimeApi.health() } }
            .onSuccess { nodes = it }
            .onFailure { error = it.message ?: "加载失败" }
    }

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("节点健康历史") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (error.isNotEmpty()) Text(error, style = MaterialTheme.typography.bodySmall)
                if (nodes.isEmpty() && error.isEmpty()) Text("暂无健康记录", style = MaterialTheme.typography.bodySmall)
                LazyColumn(modifier = Modifier.heightIn(max = 380.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    items(nodes) { n ->
                        val dotColor = when {
                            n.samples.isEmpty() -> Color.Gray
                            n.alive -> Color(0xFF22C55E)
                            else -> Color(0xFFEF4444)
                        }
                        OutlinedCard(shape = RoundedCornerShape(10.dp), modifier = Modifier.fillMaxWidth()) {
                            Column(modifier = Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    Box(modifier = Modifier.size(8.dp).clip(CircleShape).background(dotColor))
                                    Text(n.name, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
                                    Text(
                                        if (n.samples.isEmpty()) "未测速" else if (n.alive) "可用" else "不可用",
                                        style = MaterialTheme.typography.labelSmall,
                                        color = dotColor
                                    )
                                }
                                if (n.samples.isNotEmpty()) {
                                    Text(
                                        n.samples.joinToString("  ") { h ->
                                            val t = DateFormat.getTimeInstance(DateFormat.MEDIUM).format(Date(h.at * 1000))
                                            "$t ${if (h.delay > 0) "${h.delay} ms" else "失败"}"
                                        },
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant
                                    )
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text("关闭") } }
    )
}

@Composable
internal fun TrafficAnalyticsView() {
    var liveMode by rememberSaveable { mutableStateOf(true) }
    var period by rememberSaveable { mutableStateOf(SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())) }
    var dim by rememberSaveable { mutableStateOf("") }
    var summary by remember { mutableStateOf("等待实时流量采样…") }
    var entries by remember { mutableStateOf<List<RtUsage>>(emptyList()) }

    LaunchedEffect(liveMode, period) {
        if (liveMode) {
            summary = "等待实时流量采样…"
            while (isActive) {
                val res = runCatching { withContext(Dispatchers.IO) { RuntimeApi.live() } }
                res.onSuccess { live ->
                    summary = "实时速率  ↑ ${TrafficMonitor.formatBytes(live.rates.uploadRate.toDouble())}/s   ↓ ${TrafficMonitor.formatBytes(live.rates.downloadRate.toDouble())}/s"
                    entries = live.entries
                }.onFailure {
                    summary = it.message ?: "内核未运行"
                    entries = emptyList()
                    return@LaunchedEffect
                }
            }
        } else {
            summary = "历史统计（$period）"
            runCatching { withContext(Dispatchers.IO) { RuntimeApi.history(period) } }
                .onSuccess { entries = it }
                .onFailure { summary = it.message ?: "查询失败"; entries = emptyList() }
        }
    }

    val rows = remember(entries, dim) {
        val list = if (dim.isEmpty()) entries else entries.filter { it.dimension == dim }
        list.sortedByDescending { it.upload + it.download }
    }
    val maxBytes = remember(rows) { rows.maxOfOrNull { it.upload + it.download } ?: 0L }

    Column(modifier = Modifier.fillMaxSize().padding(horizontal = 20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            val today = remember { SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date()) }
            val month = remember { SimpleDateFormat("yyyy-MM", Locale.US).format(Date()) }
            FilterChip(selected = liveMode, onClick = { liveMode = true }, label = { Text("实时") })
            FilterChip(selected = !liveMode && period == today, onClick = { liveMode = false; period = today }, label = { Text("今日") })
            FilterChip(selected = !liveMode && period == month, onClick = { liveMode = false; period = month }, label = { Text("本月") })
        }
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf("" to "全部", "process" to "进程", "node" to "节点", "group" to "策略组").forEach { (k, label) ->
                FilterChip(selected = dim == k, onClick = { dim = k }, label = { Text(label, style = MaterialTheme.typography.labelSmall) })
            }
        }
        Text(summary, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        if (rows.isEmpty()) {
            Text("暂无流量记录", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else {
            LazyColumn(verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(bottom = 16.dp)) {
                items(rows) { u ->
                    val kind = when (u.dimension) { "total" -> "合计"; "node" -> "节点"; "group" -> "策略组"; else -> "进程" }
                    val ratio = if (maxBytes > 0L) ((u.upload + u.download).toFloat() / maxBytes.toFloat()).coerceIn(0f, 1f) else 0f
                    OutlinedCard(shape = RoundedCornerShape(10.dp), modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Surface(color = MaterialTheme.colorScheme.surfaceVariant, shape = RoundedCornerShape(4.dp)) {
                                    Text(kind, style = MaterialTheme.typography.labelSmall, modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp))
                                }
                                Text(u.name.ifEmpty { "全部流量" }, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f), maxLines = 1)
                                Text(
                                    "↑ ${TrafficMonitor.formatBytes(u.upload.toDouble())}  ↓ ${TrafficMonitor.formatBytes(u.download.toDouble())}",
                                    style = MaterialTheme.typography.labelSmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant
                                )
                            }
                            LinearProgressIndicator(progress = { ratio }, modifier = Modifier.fillMaxWidth().height(3.dp))
                        }
                    }
                }
            }
        }
    }
}
