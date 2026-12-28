package app.dit.client.store

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import java.util.Locale

class TrafficMonitor {
    companion object {
        const val MAX_SAMPLES = 32

        fun formatBytes(bytes: Double): String {
            val units = arrayOf("B", "KB", "MB", "GB", "TB")
            var value = bytes.coerceAtLeast(0.0)
            var idx = 0
            while (value >= 1024.0 && idx < units.lastIndex) {
                value /= 1024.0
                idx++
            }
            return if (value >= 100.0 || idx == 0) {
                String.format(Locale.ROOT, "%.0f %s", value, units[idx])
            } else {
                String.format(Locale.ROOT, "%.1f %s", value, units[idx])
            }
        }
    }

    var downloadSpeed by mutableStateOf("—")
        private set
    var uploadSpeed by mutableStateOf("—")
        private set
    var totalTraffic by mutableStateOf("0 B")
        private set
    var duration by mutableStateOf("00:00:00")
        private set
    var downloadHistory by mutableStateOf(List(MAX_SAMPLES) { 0.0 })
        private set
    var uploadHistory by mutableStateOf(List(MAX_SAMPLES) { 0.0 })
        private set

    private var connectedAtMs: Long = 0L
    private var lastSampleMs: Long = 0L
    private var lastUp: Long = 0L
    private var lastDown: Long = 0L
    private var sessionBytes: Double = 0.0

    fun reset(nowMs: Long = System.currentTimeMillis()) {
        connectedAtMs = nowMs
        lastSampleMs = 0L
        lastUp = 0L
        lastDown = 0L
        sessionBytes = 0.0
        downloadSpeed = "—"
        uploadSpeed = "—"
        totalTraffic = "0 B"
        duration = "00:00:00"
        downloadHistory = List(MAX_SAMPLES) { 0.0 }
        uploadHistory = List(MAX_SAMPLES) { 0.0 }
    }

    fun clear() {
        connectedAtMs = 0L
        lastSampleMs = 0L
        downloadSpeed = "—"
        uploadSpeed = "—"
        duration = "00:00:00"
        downloadHistory = List(MAX_SAMPLES) { 0.0 }
        uploadHistory = List(MAX_SAMPLES) { 0.0 }
    }

    fun record(upload: Long, download: Long, nowMs: Long = System.currentTimeMillis()) {
        if (connectedAtMs > 0L) {
            val sec = ((nowMs - connectedAtMs) / 1000L).coerceAtLeast(0L)
            duration = String.format(Locale.ROOT, "%02d:%02d:%02d", sec / 3600, (sec % 3600) / 60, sec % 60)
        }
        if (lastSampleMs > 0L && nowMs > lastSampleMs) {
            val seconds = (nowMs - lastSampleMs) / 1000.0
            if (seconds > 0.05) {
                val received = (if (download >= lastDown) download - lastDown else download).toDouble()
                val sent = (if (upload >= lastUp) upload - lastUp else upload).toDouble()
                val downRate = received / seconds
                val upRate = sent / seconds

                sessionBytes += received + sent
                totalTraffic = formatBytes(sessionBytes)
                downloadSpeed = formatBytes(downRate) + "/s"
                uploadSpeed = formatBytes(upRate) + "/s"
                downloadHistory = (downloadHistory + downRate).takeLast(MAX_SAMPLES)
                uploadHistory = (uploadHistory + upRate).takeLast(MAX_SAMPLES)
            }
        }
        lastSampleMs = nowMs
        lastUp = upload
        lastDown = download
    }
}
