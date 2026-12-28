package app.dit.client.ui.screens

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import com.composables.icons.lucide.Check
import com.composables.icons.lucide.ChevronDown
import com.composables.icons.lucide.ChevronUp
import com.composables.icons.lucide.Lucide
import com.composables.icons.lucide.RefreshCw
import com.composables.icons.lucide.Search
import com.composables.icons.lucide.X
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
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
import app.dit.client.model.ProxyGroup
import app.dit.client.model.ProxySortMode
import app.dit.client.ui.components.DelayBadge

@Composable
fun ProxiesScreen(
    groups: List<ProxyGroup>,
    nodes: List<Node>,
    delays: Map<Long, Long>,
    testingGroups: Set<String>,
    isTestingAll: Boolean,
    onSelectProxy: (group: String, proxy: String) -> Unit,
    onUnfixGroup: (group: String) -> Unit,
    onTestAll: () -> Unit,
    onTestGroup: (ProxyGroup) -> Unit,
    onTestNode: (Long) -> Unit,
    onOpenSubscriptions: () -> Unit
) {
    var search by rememberSaveable { mutableStateOf("") }
    var sortMode by rememberSaveable { mutableStateOf(ProxySortMode.Default) }
    var expandedGroups by remember { mutableStateOf(setOf<String>()) }
    var initialized by remember { mutableStateOf(false) }

    LaunchedEffect(groups) {
        if (!initialized && groups.isNotEmpty()) {
            expandedGroups = setOf(groups.first().name)
            initialized = true
        }
    }

    val nodesByName = remember(nodes) { nodes.associateBy { it.name } }

    fun delayFor(name: String, group: ProxyGroup): Long? {
        val nodeId = nodesByName[name]?.id
        if (nodeId != null && delays.containsKey(nodeId)) return delays[nodeId]
        return group.memberDelays[name]
    }

    val filtered = remember(groups, search, sortMode, delays) {
        val q = search.trim()
        groups.mapNotNull { group ->
            val groupMatches = q.isEmpty() || group.name.contains(q, ignoreCase = true)
            val list = if (groupMatches) {
                group.proxies
            } else {
                group.proxies.filter { it.contains(q, ignoreCase = true) }
            }
            if (list.isEmpty() && !groupMatches) return@mapNotNull null

            val sorted = when (sortMode) {
                ProxySortMode.Default -> list
                ProxySortMode.Delay -> list.sortedBy { name ->
                    val d = delayFor(name, group) ?: Long.MAX_VALUE
                    if (d > 0) d else Long.MAX_VALUE - 1
                }
                ProxySortMode.Name -> list.sortedBy { it.lowercase() }
            }
            group to sorted
        }
    }

    val allExpanded = filtered.isNotEmpty() && filtered.all { expandedGroups.contains(it.first.name) }

    Column(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 20.dp, vertical = 14.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                var showHealth by remember { mutableStateOf(false) }
                OutlinedButton(onClick = { showHealth = true }) { Text("健康历史") }
                if (showHealth) HealthDialog { showHealth = false }
                if (groups.isNotEmpty()) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        OutlinedButton(
                            onClick = { sortMode = sortMode.next() },
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                        ) {
                            Text(sortMode.label, style = MaterialTheme.typography.labelLarge)
                        }
                        FilledTonalButton(
                            onClick = onTestAll,
                            enabled = !isTestingAll,
                            contentPadding = PaddingValues(horizontal = 12.dp, vertical = 0.dp)
                        ) {
                            if (isTestingAll) {
                                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                            } else {
                                Text("全部测速", style = MaterialTheme.typography.labelLarge)
                            }
                        }
                        IconButton(onClick = {
                            expandedGroups = if (allExpanded) emptySet() else filtered.map { it.first.name }.toSet()
                        }) {
                            Icon(
                                if (allExpanded) Lucide.ChevronUp else Lucide.ChevronDown,
                                contentDescription = if (allExpanded) "折叠全部" else "展开全部"
                            )
                        }
                    }
                }
            }

            if (groups.isNotEmpty()) {
                OutlinedTextField(
                    value = search,
                    onValueChange = { search = it },
                    placeholder = { Text("搜索分组或节点") },
                    singleLine = true,
                    leadingIcon = { Icon(Lucide.Search, contentDescription = null) },
                    trailingIcon = {
                        if (search.isNotEmpty()) {
                            IconButton(onClick = { search = "" }) {
                                Icon(Lucide.X, contentDescription = "清除")
                            }
                        }
                    },
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.fillMaxWidth()
                )
            }
        }

        if (filtered.isEmpty()) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        if (search.isEmpty()) "暂无代理分组" else "没有匹配的分组或节点",
                        style = MaterialTheme.typography.titleMedium
                    )
                    Text(
                        if (search.isEmpty()) "导入订阅后即可在此选择和测速节点" else "尝试修改搜索关键词",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                    if (groups.isEmpty()) {
                        androidx.compose.material3.Button(onClick = onOpenSubscriptions, modifier = Modifier.padding(top = 4.dp)) {
                            Text("添加订阅")
                        }
                    }
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 20.dp, end = 20.dp, bottom = 20.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                items(filtered, key = { it.first.name }) { (group, proxies) ->
                    val expanded = expandedGroups.contains(group.name)
                    val testing = testingGroups.contains(group.name)
                    ProxyGroupCard(
                        group = group,
                        proxies = proxies,
                        expanded = expanded,
                        testing = testing,
                        nodesByName = nodesByName,
                        delayProvider = { name -> delayFor(name, group) },
                        onToggleExpand = {
                            expandedGroups = if (expanded) expandedGroups - group.name else expandedGroups + group.name
                        },
                        onTestGroup = { onTestGroup(group) },
                        onSelectProxy = { name -> onSelectProxy(group.name, name) },
                        onUnfixGroup = { onUnfixGroup(group.name) },
                        onTestNode = onTestNode
                    )
                }
            }
        }
    }
}

@Composable
private fun ProxyGroupCard(
    group: ProxyGroup,
    proxies: List<String>,
    expanded: Boolean,
    testing: Boolean,
    nodesByName: Map<String, Node>,
    delayProvider: (String) -> Long?,
    onToggleExpand: () -> Unit,
    onTestGroup: () -> Unit,
    onSelectProxy: (String) -> Unit,
    onUnfixGroup: () -> Unit,
    onTestNode: (Long) -> Unit
) {
    OutlinedCard(
        shape = RoundedCornerShape(14.dp),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable(onClick = onToggleExpand),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Icon(
                    if (expanded) Lucide.ChevronDown else Lucide.ChevronUp,
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.size(18.dp)
                )
                Spacer(Modifier.width(6.dp))
                Text(
                    group.name,
                    style = MaterialTheme.typography.titleSmall,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                Spacer(Modifier.width(8.dp))
                Surface(
                    color = MaterialTheme.colorScheme.surfaceVariant,
                    shape = RoundedCornerShape(6.dp)
                ) {
                    Text(
                        group.metaLabel,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp)
                    )
                }

                Spacer(Modifier.weight(1f))

                IconButton(onClick = onTestGroup, enabled = !testing, modifier = Modifier.size(30.dp)) {
                    if (testing) {
                        CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp)
                    } else {
                        Icon(
                            Lucide.RefreshCw,
                            contentDescription = "测试该组延迟",
                            modifier = Modifier.size(16.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }

                if (group.isFixed) {
                    TextButton(
                        onClick = onUnfixGroup,
                        contentPadding = PaddingValues(horizontal = 6.dp, vertical = 0.dp)
                    ) {
                        Text(
                            "恢复自动",
                            style = MaterialTheme.typography.labelSmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant
                        )
                    }
                }

                if (group.now.isNotEmpty()) {
                    Spacer(Modifier.width(4.dp))
                    Surface(
                        color = MaterialTheme.colorScheme.primaryContainer,
                        shape = RoundedCornerShape(6.dp)
                    ) {
                        Text(
                            group.nowDisplay,
                            style = MaterialTheme.typography.labelSmall,
                            fontWeight = FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onPrimaryContainer,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp)
                        )
                    }
                }
            }

            if (expanded) {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    proxies.chunked(2).forEach { rowItems ->
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            rowItems.forEach { name ->
                                val node = nodesByName[name]
                                val rawType = group.memberTypes[name] ?: node?.protocol ?: when (name) {
                                    "DIRECT" -> "直连"
                                    "REJECT" -> "拒绝"
                                    else -> ""
                                }
                                val typeLabel = rawType.ifEmpty { "策略" }
                                NodeCard(
                                    name = name,
                                    typeLabel = typeLabel,
                                    selected = group.now == name,
                                    delay = delayProvider(name),
                                    onSelect = if (group.isSelectable) ({ onSelectProxy(name) }) else null,
                                    onTestDelay = node?.let { n -> { onTestNode(n.id) } },
                                    modifier = Modifier.weight(1f)
                                )
                            }
                            if (rowItems.size == 1) {
                                Spacer(Modifier.weight(1f))
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun NodeCard(
    name: String,
    typeLabel: String,
    selected: Boolean,
    delay: Long?,
    onSelect: (() -> Unit)?,
    onTestDelay: (() -> Unit)?,
    modifier: Modifier = Modifier
) {
    Surface(
        onClick = { onSelect?.invoke() },
        enabled = onSelect != null,
        shape = RoundedCornerShape(10.dp),
        color = if (selected) {
            MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f)
        } else {
            MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.35f)
        },
        border = BorderStroke(
            width = 1.dp,
            color = if (selected) {
                MaterialTheme.colorScheme.primary.copy(alpha = 0.6f)
            } else {
                MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.6f)
            }
        ),
        modifier = modifier
    ) {
        Column(
            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    name,
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f)
                )
                if (selected) {
                    Icon(
                        Lucide.Check,
                        contentDescription = "已选中",
                        tint = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.size(16.dp)
                    )
                }
            }
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    typeLabel,
                    style = MaterialTheme.typography.labelSmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
                if (onTestDelay != null || delay != null) {
                    DelayBadge(delay = delay, onClick = onTestDelay)
                }
            }
        }
    }
}
