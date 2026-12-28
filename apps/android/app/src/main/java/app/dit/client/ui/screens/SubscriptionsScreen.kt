package app.dit.client.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import com.composables.icons.lucide.Ellipsis
import com.composables.icons.lucide.Lucide
import com.composables.icons.lucide.Pencil
import com.composables.icons.lucide.Plus
import com.composables.icons.lucide.Share2
import com.composables.icons.lucide.Trash2
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import app.dit.client.model.Node
import app.dit.client.model.SubscriptionDetail
import app.dit.client.store.TrafficMonitor
import java.time.Instant
import java.time.ZoneId

@Composable
fun SubscriptionsScreen(
    nodes: List<Node>,
    details: Map<String, SubscriptionDetail>,
    activeProfile: String,
    profiles: List<Pair<String, String>>,
    onSelectProfile: (String) -> Unit,
    autoUpdateHours: Int,
    active: Boolean,
    busy: Boolean,
    onSelectAutoUpdateHours: (Int) -> Unit,
    onSaveFeed: (id: String, input: String) -> Unit,
    onRefreshFeed: (String) -> Unit,
    onRefreshAll: () -> Unit,
    onCopyUrl: (String) -> Unit,
    onRemoveFeed: (String) -> Unit
) {
    val feeds = remember(nodes) {
        nodes.groupBy { it.feed }.entries.sortedBy { it.key }
    }
    val editable = !active && !busy

    var editorTarget by remember { mutableStateOf<Pair<String, String>?>(null) }
    var editingExisting by remember { mutableStateOf(false) }
    var pendingDelete by remember { mutableStateOf<String?>(null) }

    Column(modifier = Modifier.fillMaxSize()) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween
        ) {
            var showProviders by remember { mutableStateOf(false) }
            OutlinedButton(onClick = { showProviders = true }) { Text("提供者") }
            if (showProviders) ProvidersDialog { showProviders = false }
            Text("订阅", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold)
            if (feeds.isNotEmpty()) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedButton(
                        onClick = onRefreshAll,
                        enabled = editable
                    ) {
                        Text("全部更新")
                    }
                    Button(
                        onClick = {
                            editingExisting = false
                            editorTarget = "" to ""
                        },
                        enabled = editable
                    ) {
                        Text("添加订阅")
                    }
                }
            }
        }

        if (feeds.isNotEmpty()) {
            var profileMenu by remember { mutableStateOf(false) }
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text("生效配置档案", style = MaterialTheme.typography.titleSmall)
                Box {
                    OutlinedButton(onClick = { profileMenu = true }, enabled = !busy) {
                        Text(profiles.firstOrNull { it.first == activeProfile }?.second ?: "自动（兼容）", maxLines = 1)
                    }
                    DropdownMenu(expanded = profileMenu, onDismissRequest = { profileMenu = false }) {
                        DropdownMenuItem(text = { Text("自动（兼容）") }, onClick = {
                            profileMenu = false
                            onSelectProfile("")
                        })
                        profiles.forEach { (id, name) ->
                            DropdownMenuItem(
                                text = { Text(name + if (id == activeProfile) " ✓" else "") },
                                onClick = { profileMenu = false; onSelectProfile(id) }
                            )
                        }
                    }
                }
            }
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp, vertical = 2.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text("自动更新", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                listOf(0 to "关", 6 to "6h", 12 to "12h", 24 to "24h").forEach { (hours, label) ->
                    FilterChip(
                        selected = autoUpdateHours == hours,
                        onClick = { onSelectAutoUpdateHours(hours) },
                        label = { Text(label) }
                    )
                }
            }
        }

        if (busy) {
            LinearProgressIndicator(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 20.dp)
            )
        }

        if (active) {
            Text(
                "管理订阅前请先断开 VPN",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 20.dp, vertical = 4.dp)
            )
        }

        if (feeds.isEmpty()) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Column(
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(8.dp)
                ) {
                    Text("暂无订阅", style = MaterialTheme.typography.titleMedium)
                    Text(
                        "支持订阅链接、Clash YAML 和节点链接",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    Button(
                        onClick = {
                            editingExisting = false
                            editorTarget = "" to ""
                        },
                        enabled = editable,
                        modifier = Modifier.padding(top = 6.dp)
                    ) {
                        Icon(Lucide.Plus, contentDescription = null)
                        Text("添加订阅", modifier = Modifier.padding(start = 6.dp))
                    }
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(horizontal = 20.dp, vertical = 8.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                items(feeds, key = { it.key }) { (id, groupNodes) ->
                    val detail = details[id]
                    SubscriptionCard(
                        id = id,
                        nodeCount = groupNodes.size,
                        detail = detail,
                        editable = editable,
                        onRefresh = { onRefreshFeed(id) },
                        onEdit = {
                            editingExisting = true
                            editorTarget = id to (detail?.source ?: "")
                        },
                        onCopyUrl = {
                            detail?.source?.takeIf { it.isNotEmpty() }?.let(onCopyUrl)
                        },
                        onDelete = { pendingDelete = id }
                    )
                }
            }
        }
    }

    editorTarget?.let { (initialId, initialSource) ->
        SubscriptionEditorDialog(
            initialId = initialId,
            initialSource = initialSource,
            editingExisting = editingExisting,
            existingIds = feeds.map { it.key }.toSet(),
            onDismiss = { editorTarget = null },
            onConfirm = { id, input ->
                editorTarget = null
                onSaveFeed(id, input)
            }
        )
    }

    pendingDelete?.let { id ->
        AlertDialog(
            onDismissRequest = { pendingDelete = null },
            title = { Text("删除订阅「$id」？") },
            text = { Text("此订阅下的所有节点也将被删除。") },
            confirmButton = {
                TextButton(onClick = {
                    pendingDelete = null
                    onRemoveFeed(id)
                }) { Text("删除", color = MaterialTheme.colorScheme.error) }
            },
            dismissButton = {
                TextButton(onClick = { pendingDelete = null }) { Text("取消") }
            }
        )
    }
}

@Composable
private fun SubscriptionCard(
    id: String,
    nodeCount: Int,
    detail: SubscriptionDetail?,
    editable: Boolean,
    onRefresh: () -> Unit,
    onEdit: () -> Unit,
    onCopyUrl: () -> Unit,
    onDelete: () -> Unit
) {
    var menuExpanded by remember { mutableStateOf(false) }
    val isRemote = detail?.isRemote == true
    val usageText = remember(detail) { formatUsage(detail) }

    OutlinedCard(
        shape = RoundedCornerShape(14.dp),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    id,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Text(
                    "$nodeCount 个节点" + if (isRemote) " · 远程订阅" else " · 本地导入",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant
                )
                if (usageText != null) {
                    Text(
                        usageText,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
                detail?.usageProgress?.let { progress ->
                    LinearProgressIndicator(
                        progress = { progress },
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(top = 2.dp, end = 8.dp)
                    )
                }
            }

            OutlinedButton(onClick = onRefresh, enabled = editable && isRemote) {
                Text("更新")
            }

            Box {
                IconButton(onClick = { menuExpanded = true }, enabled = editable) {
                    Icon(Lucide.Ellipsis, contentDescription = "更多操作")
                }
                DropdownMenu(expanded = menuExpanded, onDismissRequest = { menuExpanded = false }) {
                    DropdownMenuItem(
                        text = { Text("编辑订阅") },
                        leadingIcon = { Icon(Lucide.Pencil, contentDescription = null) },
                        onClick = {
                            menuExpanded = false
                            onEdit()
                        }
                    )
                    DropdownMenuItem(
                        text = { Text("复制订阅地址") },
                        enabled = isRemote,
                        leadingIcon = { Icon(Lucide.Share2, contentDescription = null) },
                        onClick = {
                            menuExpanded = false
                            onCopyUrl()
                        }
                    )
                    HorizontalDivider()
                    DropdownMenuItem(
                        text = { Text("删除订阅", color = MaterialTheme.colorScheme.error) },
                        leadingIcon = {
                            Icon(
                                Lucide.Trash2,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.error
                            )
                        },
                        onClick = {
                            menuExpanded = false
                            onDelete()
                        }
                    )
                }
            }
        }
    }
}

private fun formatUsage(detail: SubscriptionDetail?): String? {
    if (detail == null) return null
    val parts = mutableListOf<String>()
    val used = detail.usedBytes
    val total = detail.total
    if (used != null && total != null && total > 0L) {
        parts += "已用 ${TrafficMonitor.formatBytes(used)} / ${TrafficMonitor.formatBytes(total.toDouble())}"
    }
    val expire = detail.expire
    if (expire != null && expire > 0L) {
        val date = Instant.ofEpochSecond(expire).atZone(ZoneId.systemDefault()).toLocalDate()
        parts += "到期 $date"
    }
    return parts.takeIf { it.isNotEmpty() }?.joinToString(" · ")
}

@Composable
private fun SubscriptionEditorDialog(
    initialId: String,
    initialSource: String,
    editingExisting: Boolean,
    existingIds: Set<String>,
    onDismiss: () -> Unit,
    onConfirm: (id: String, input: String) -> Unit
) {
    var name by rememberSaveable { mutableStateOf(initialId) }
    var input by rememberSaveable { mutableStateOf(initialSource) }
    val trimmedName = name.trim()
    val duplicate = !editingExisting && trimmedName.isNotEmpty() && existingIds.contains(trimmedName)

    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(if (editingExisting) "编辑订阅" else "添加订阅") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                OutlinedTextField(
                    value = name,
                    onValueChange = { name = it.take(64) },
                    enabled = !editingExisting,
                    label = { Text("订阅名称") },
                    placeholder = { Text("例如：home") },
                    singleLine = true,
                    isError = duplicate,
                    supportingText = if (duplicate) {
                        { Text("名称已存在") }
                    } else null,
                    modifier = Modifier.fillMaxWidth()
                )
                OutlinedTextField(
                    value = input,
                    onValueChange = { input = it },
                    label = { Text("订阅链接、Clash YAML 或节点链接") },
                    minLines = 3,
                    maxLines = 6,
                    modifier = Modifier.fillMaxWidth()
                )
            }
        },
        confirmButton = {
            Button(
                onClick = { onConfirm(trimmedName, input.trim()) },
                enabled = trimmedName.isNotEmpty() && input.isNotBlank() && !duplicate
            ) { Text(if (editingExisting) "保存" else "添加") }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text("取消") }
        }
    )
}
