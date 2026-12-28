package app.dit.client.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import app.dit.client.store.TrafficMonitor


@Composable
fun SettingsScreen(
    mixedPort: Int,
    allowLAN: Boolean,
    kernelMemory: Long,
    onSaveMixedPort: (Int) -> Unit,
    onCopyMixedAddress: () -> Unit,
    onToggleAllowLAN: (Boolean) -> Unit,
    onFlushDNS: () -> Unit,
    onOpenRules: () -> Unit,
    onOpenLogs: () -> Unit,
    onRefreshKernel: () -> Unit
) {
    LaunchedEffect(Unit) { onRefreshKernel() }
    var portInput by rememberSaveable { mutableStateOf(mixedPort.toString()) }
    LaunchedEffect(mixedPort) { portInput = mixedPort.toString() }
    val parsedPort = portInput.trim().toIntOrNull()
    val validPort = parsedPort != null && parsedPort in 1024..65535
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(20.dp),
        verticalArrangement = Arrangement.spacedBy(18.dp)
    ) {
        item {
            Text("设置", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
        }

        item {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    "流量接管",
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                SettingCard(
                    title = "TUN 模式（Android VpnService）",
                    subtitle = "连接后通过系统 VPN 接管除 dit 外的应用流量"
                )
            }
        }

        item {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    "网络",
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                OutlinedCard(
                    shape = RoundedCornerShape(14.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 14.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                            Text("混合监听地址", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                            Text(
                                "http://127.0.0.1:$mixedPort",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant
                            )
                        }
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            OutlinedTextField(
                                value = portInput,
                                onValueChange = { portInput = it.filter(Char::isDigit).take(5) },
                                singleLine = true,
                                label = { Text("端口") },
                                modifier = Modifier.width(110.dp)
                            )
                            Button(
                                enabled = validPort && parsedPort != mixedPort,
                                onClick = { parsedPort?.let(onSaveMixedPort) }
                            ) { Text("保存") }
                            OutlinedButton(onClick = onCopyMixedAddress) { Text("复制") }
                        }
                    }
                }
                SettingCard(
                    title = "允许局域网连接",
                    subtitle = "允许同一局域网内的其他设备连接本地代理端口"
                ) {
                    Switch(checked = allowLAN, onCheckedChange = onToggleAllowLAN)
                }
            }
        }

        item {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(
                    "诊断与内核",
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                var managing by rememberSaveable { mutableStateOf(false) }
                OutlinedButton(onClick = { managing = true }) { Text("运行时管理") }
                if (managing) RuntimeDialog { managing = false }
                SettingCard(
                    title = "分流规则",
                    subtitle = "查看当前生效的内核分流规则列表"
                ) {
                    OutlinedButton(onClick = onOpenRules) { Text("查看") }
                }
                SettingCard(
                    title = "运行日志",
                    subtitle = "查看内核连接与订阅更新诊断日志"
                ) {
                    OutlinedButton(onClick = onOpenLogs) { Text("查看") }
                }
                SettingCard(
                    title = "内核维护",
                    subtitle = if (kernelMemory > 0L) "内核内存占用：${TrafficMonitor.formatBytes(kernelMemory.toDouble())}" else "内核未运行"
                ) {
                    OutlinedButton(enabled = kernelMemory > 0L, onClick = onFlushDNS) { Text("清空 DNS") }
                }
            }
        }
    }
}

@Composable
private fun SettingCard(
    title: String,
    subtitle: String,
    trailing: (@Composable () -> Unit)? = null
) {
    OutlinedCard(
        shape = RoundedCornerShape(14.dp),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold)
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            trailing?.invoke()
        }
    }
}
