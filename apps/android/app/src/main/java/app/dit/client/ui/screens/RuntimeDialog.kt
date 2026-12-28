package app.dit.client.ui.screens

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import app.dit.client.store.*
import java.time.Instant
import java.time.LocalDate
import java.time.YearMonth
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

internal enum class RuntimeSection(val label: String) {
    Home("运行时管理"), Settings("运行配置"), DNS("DNS 与嗅探"), Tun("TUN"),
    Health("节点健康"), Providers("提供者"), Rules("规则与命中"),
    Live("实时流量"), History("历史流量"), Geo("地理数据库")
}

@Composable
internal fun RuntimeLink(label: String, initial: RuntimeSection) {
    var open by remember { mutableStateOf(false) }
    TextButton(onClick = { open = true }, contentPadding = PaddingValues(2.dp)) { Text(label) }
    if (open) RuntimeDialog(initial) { open = false }
}

private fun bytes(n: Long) = TrafficMonitor.formatBytes(n.toDouble())
private fun timestamp(epoch: Long) = Instant.ofEpochSecond(epoch).atZone(ZoneId.systemDefault())
    .format(DateTimeFormatter.ofPattern("MM-dd HH:mm:ss"))

@Composable
private fun Setting(label: String, value: Boolean, change: (Boolean) -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Text(label, Modifier.weight(1f))
        Switch(checked = value, onCheckedChange = change)
    }
}

@Composable
private fun Usage(u: RtUsage) {
    val kind = when (u.dimension) {
        "total" -> "合计"
        "node" -> "节点"
        "group" -> "策略组"
        else -> "进程"
    }
    Column {
        Text("$kind ${u.name}", style = MaterialTheme.typography.titleSmall)
        Text("↑ ${bytes(u.upload)}    ↓ ${bytes(u.download)}")
    }
}

@Composable
internal fun RuntimeDialog(initial: RuntimeSection = RuntimeSection.Home, close: () -> Unit) {
    var section by remember { mutableStateOf(initial) }
    val scope = rememberCoroutineScope()
    var busy by remember { mutableStateOf(false) }
    var notice by remember(section) { mutableStateOf("") }
    var config by remember { mutableStateOf<RtRuntime?>(null) }
    var nodes by remember { mutableStateOf(emptyList<RtHealth>()) }
    var providers by remember { mutableStateOf(emptyList<RtProvider>()) }
    var rules by remember { mutableStateOf(emptyList<RtRule>()) }
    var live by remember { mutableStateOf<RtLiveTraffic?>(null) }
    var history by remember { mutableStateOf(emptyList<RtUsage>()) }
    var period by remember { mutableStateOf(LocalDate.now().toString()) }

    suspend fun load() {
        when (section) {
            RuntimeSection.Settings, RuntimeSection.DNS, RuntimeSection.Tun ->
                config = withContext(Dispatchers.IO) { RuntimeApi.inspect() }
            RuntimeSection.Health -> nodes = withContext(Dispatchers.IO) { RuntimeApi.health() }
            RuntimeSection.Providers -> providers = withContext(Dispatchers.IO) { RuntimeApi.providers() }
            RuntimeSection.Rules -> rules = withContext(Dispatchers.IO) { RuntimeApi.rules() }
            RuntimeSection.History -> history = withContext(Dispatchers.IO) { RuntimeApi.history(period.trim()) }
            else -> Unit
        }
    }

    fun submit(work: () -> String = { "" }) {
        if (busy) return
        busy = true
        scope.launch {
            try {
                notice = withContext(Dispatchers.IO) { work() }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                notice = e.message ?: "操作失败"
            } finally { busy = false }
        }
    }

    fun apply(value: RtOverrides) = submit { RuntimeApi.apply(value); "已保存" }

    LaunchedEffect(section) {
        if (section == RuntimeSection.Live) {
            try {
                while (true) live = withContext(Dispatchers.IO) { RuntimeApi.live() }
            } catch (e: CancellationException) { throw e }
            catch (e: Exception) { notice = e.message ?: "采样失败" }
        } else submit()
    }

    AlertDialog(
        onDismissRequest = close,
        title = { Text(section.label) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                if (notice.isNotEmpty()) Text(notice, style = MaterialTheme.typography.bodySmall)
                key(section) {
                    LazyColumn(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                        when (section) {
                            RuntimeSection.Home -> items(RuntimeSection.entries.drop(1)) { page ->
                                OutlinedButton({ section = page }, Modifier.fillMaxWidth(), enabled = !busy) { Text(page.label) }
                            }
                            RuntimeSection.Settings -> config?.let { r ->
                                item { Text("${r.mode} · Mixed ${r.mixedPort}") }
                                item { Setting("TCP 并发", r.tcp) { apply(RtOverrides(tcp = it)) } }
                                item { Setting("统一延迟", r.unified) { apply(RtOverrides(unified = it)) } }
                                item { Text("日志等级") }
                                items(listOf("debug", "info", "warning", "error", "silent")) { level ->
                                    FilterChip(r.log == level, { apply(RtOverrides(log = level)) }, { Text(level) })
                                }
                            }
                            RuntimeSection.Tun -> config?.let { r ->
                                item { Text("${r.stack} · MTU ${r.mtu}\nDNS ${r.hijack.joinToString()}") }
                                if (r.vpn) item { Text("协议栈与 MTU 由系统 VPN 管理") }
                                else {
                                    items(listOf("mixed", "system", "gvisor")) { stack ->
                                        FilterChip(r.stack == stack, { apply(RtOverrides(stack = stack)) }, { Text(stack) })
                                    }
                                    item {
                                        var text by remember { mutableStateOf("") }
                                        OutlinedTextField(text, { text = it }, label = { Text("MTU 1280–65535") })
                                        Button({ apply(RtOverrides(mtu = text.toInt())) }, enabled = (text.toIntOrNull() ?: 0) in 1280..65535) { Text("应用") }
                                    }
                                }
                            }
                            RuntimeSection.DNS -> config?.let { r ->
                                item { Text("${r.dnsMode} · ${r.servers} 个上游 · ${r.fakeRange}") }
                                item {
                                    var host by remember { mutableStateOf("") }
                                    OutlinedTextField(host, { host = it }, label = { Text("域名或 FakeIP") })
                                    Row {
                                        TextButton({ submit { RuntimeApi.resolve(host).joinToString("\n") { "${it.kind} ${it.result} · ${it.millis} ms" } } }) { Text("解析") }
                                        TextButton({ submit { RuntimeApi.reverse(host) } }) { Text("反查") }
                                    }
                                }
                                item { Setting("内置 DNS", r.dns) { apply(RtOverrides(dns = it)) } }
                                item { Setting("DNS IPv6", r.ipv6) { apply(RtOverrides(ipv6 = it)) } }
                                item { Setting("FakeIP", r.fake) { apply(RtOverrides(fake = it)) } }
                                item { Setting("域名嗅探", r.sniffer) { apply(RtOverrides(sniffer = it)) } }
                                item { Setting("覆盖目标", r.overrideDest) { apply(RtOverrides(overrideDest = it)) } }
                                item {
                                    var servers by remember { mutableStateOf("") }
                                    OutlinedTextField(servers, { servers = it }, label = { Text("DNS 地址，逗号分隔") })
                                    Button({ apply(RtOverrides(servers = servers.split(',').map { it.trim() })) }) { Text("替换上游") }
                                }
                                item { OutlinedButton({ submit { RuntimeApi.clearDNS(); "已清理 DNS" } }) { Text("清理 DNS 缓存") } }
                                item { OutlinedButton({ submit { RuntimeApi.clearFakeIP(); "已清理 FakeIP" } }) { Text("清理 FakeIP 映射") } }
                            }
                            RuntimeSection.Providers -> {
                                if (!busy && providers.isEmpty()) item { Text("没有外部提供者") }
                                items(providers) { p ->
                                    Column {
                                        Text("${p.name} · ${p.kind} · ${p.vehicle} · ${p.count} 项")
                                        p.updatedAt?.takeUnless { it.startsWith("0001") }?.let { Text(it) }
                                        p.subscriptionInfo?.let { q ->
                                            Text("已用 ${bytes(q.upload + q.download)}" + if (q.total > 0) " / ${bytes(q.total)}" else "")
                                            if (q.expire > 0) Text("到期 ${timestamp(q.expire)}")
                                        }
                                        p.lastError?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                                        Row {
                                            if (p.vehicle != "Inline") TextButton({ submit { RuntimeApi.updateProvider(RtProviderRef(p.kind, p.name)); "已更新" } }) { Text("更新") }
                                            if (p.kind == "Proxy") TextButton({ submit { RuntimeApi.checkProvider(p.name); "检查完成" } }) { Text("健康检查") }
                                        }
                                    }
                                }
                            }
                            RuntimeSection.Health -> items(nodes) { n ->
                                val status = if (n.samples.isEmpty()) "未测速" else if (n.alive) "可用" else "不可用"
                                Column {
                                    Text("${n.name} · $status")
                                    n.samples.forEach { p -> Text(timestamp(p.at) + if (p.delay > 0) "  ${p.delay} ms" else "  失败", style = MaterialTheme.typography.bodySmall) }
                                }
                            }
                            RuntimeSection.Rules -> items(rules) { r ->
                                Setting("${r.type} ${r.payload} → ${r.proxy}\n命中 ${r.hits} / 未命中 ${r.misses}", !r.disabled) { on ->
                                    submit { RuntimeApi.setRule(RtRuleChange(r.index, r.generation, !on)); "" }
                                }
                            }
                            RuntimeSection.Live -> live?.let { s ->
                                item { Text("↑ ${bytes(s.rates.uploadRate)}/s  ↓ ${bytes(s.rates.downloadRate)}/s") }
                                items(s.entries) { Usage(it) }
                            }
                            RuntimeSection.History -> {
                                item {
                                    OutlinedTextField(period, { period = it }, label = { Text("yyyy-MM-dd 或 yyyy-MM") })
                                    Row {
                                        TextButton({ period = LocalDate.now().toString(); submit() }) { Text("今天") }
                                        TextButton({ period = YearMonth.now().toString(); submit() }) { Text("本月") }
                                        TextButton({ submit() }) { Text("查询") }
                                    }
                                    Text("分类采样可能遗漏短连接，策略组统计可重叠。")
                                }
                                if (!busy && history.isEmpty()) item { Text("暂无记录") }
                                items(history) { Usage(it) }
                            }
                            RuntimeSection.Geo -> {
                                item { Text("更新后重新加载订阅以使用新数据") }
                                item { Button({ submit { RuntimeApi.updateGeoIP(); "已更新" } }) { Text("更新 GEOIP / MMDB") } }
                                item { Button({ submit { RuntimeApi.updateGeoSite(); "已更新" } }) { Text("更新 GEOSITE") } }
                            }
                        }
                    }
                }
            }
        },
        dismissButton = { if (section != RuntimeSection.Home) TextButton({ section = RuntimeSection.Home }, enabled = !busy) { Text("目录") } },
        confirmButton = { Button(close) { Text("关闭") } }
    )
}
