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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import app.dit.client.model.LogEntry
import com.composables.icons.lucide.ArrowLeft
import com.composables.icons.lucide.Copy
import com.composables.icons.lucide.Lucide
import com.composables.icons.lucide.Search
import com.composables.icons.lucide.Trash2
import com.composables.icons.lucide.X
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LogsScreen(
    logs: List<LogEntry>,
    onBack: () -> Unit,
    onRefresh: () -> Unit,
    onCopyLogs: (String, Int) -> Unit
) {
    var showInfo by rememberSaveable { mutableStateOf(true) }
    var showWarn by rememberSaveable { mutableStateOf(true) }
    var showError by rememberSaveable { mutableStateOf(true) }
    var isPaused by rememberSaveable { mutableStateOf(false) }
    var clearedAt by rememberSaveable { mutableStateOf<String?>(null) }
    var search by rememberSaveable { mutableStateOf("") }

    LaunchedEffect(isPaused) {
        while (isActive) {
            if (!isPaused) onRefresh()
            delay(2000)
        }
    }

    val filtered = remember(logs, showInfo, showWarn, showError, clearedAt, search) {
        val q = search.trim()
        logs.filter { entry ->
            val afterClear = clearedAt == null || entry.time > clearedAt!!
            val levelMatch = when (entry.level.lowercase()) {
                "error" -> showError
                "warn" -> showWarn
                else -> showInfo
            }
            afterClear && levelMatch && (q.isEmpty() || entry.message.contains(q, ignoreCase = true))
        }
    }

    Column(modifier = Modifier.fillMaxSize()) {
        TopAppBar(
            title = { Text("运行日志", fontWeight = FontWeight.SemiBold) },
            navigationIcon = {
                IconButton(onClick = onBack) {
                    Icon(Lucide.ArrowLeft, contentDescription = "返回")
                }
            },
            actions = {
                TextButton(onClick = {
                    isPaused = !isPaused
                    if (!isPaused) onRefresh()
                }) { Text(if (isPaused) "继续" else "暂停") }
                IconButton(
                    enabled = filtered.isNotEmpty(),
                    onClick = {
                        val text = filtered.joinToString("\n") {
                            "[${it.shortTime}] [${it.level.uppercase()}] ${it.message}"
                        }
                        onCopyLogs(text, filtered.size)
                    }
                ) { Icon(Lucide.Copy, contentDescription = "复制") }
                IconButton(
                    enabled = filtered.isNotEmpty(),
                    onClick = { clearedAt = logs.firstOrNull()?.time ?: "9" }
                ) { Icon(Lucide.Trash2, contentDescription = "清空") }
            }
        )

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 4.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            OutlinedTextField(
                value = search,
                onValueChange = { search = it },
                placeholder = { Text("过滤日志") },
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

            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(selected = showInfo, onClick = { showInfo = !showInfo }, label = { Text("Info") })
                FilterChip(selected = showWarn, onClick = { showWarn = !showWarn }, label = { Text("Warn") })
                FilterChip(selected = showError, onClick = { showError = !showError }, label = { Text("Error") })
            }
        }

        if (filtered.isEmpty()) {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text("暂无日志", style = MaterialTheme.typography.titleMedium)
                    Text(
                        "连接或操作后的内核诊断日志会显示在这里",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant
                    )
                }
            }
        } else {
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(16.dp)
            ) {
                item {
                    OutlinedCard(shape = RoundedCornerShape(14.dp), modifier = Modifier.fillMaxWidth()) {
                        Column(modifier = Modifier.fillMaxWidth()) {
                            filtered.forEachIndexed { idx, entry ->
                                LogRow(entry)
                                if (idx < filtered.lastIndex) {
                                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant.copy(alpha = 0.45f))
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun LogRow(entry: LogEntry) {
    val levelColor = when (entry.level.lowercase()) {
        "error" -> MaterialTheme.colorScheme.error
        "warn" -> Color(0xFFD9822B)
        else -> MaterialTheme.colorScheme.primary
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 12.dp, vertical = 6.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.Top
    ) {
        Text(
            entry.shortTime,
            style = MaterialTheme.typography.labelSmall.copy(fontFamily = FontFamily.Monospace),
            color = MaterialTheme.colorScheme.onSurfaceVariant
        )
        Text(
            entry.level.uppercase(),
            style = MaterialTheme.typography.labelSmall.copy(fontWeight = FontWeight.SemiBold, fontFamily = FontFamily.Monospace),
            color = levelColor
        )
        Text(
            entry.message,
            style = MaterialTheme.typography.bodySmall.copy(fontFamily = FontFamily.Monospace),
            modifier = Modifier.weight(1f)
        )
    }
}
