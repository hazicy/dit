package app.dit.client

import android.app.PendingIntent
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import app.dit.client.store.Core
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class DitTileService : TileService() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var listenJob: Job? = null

    override fun onStartListening() {
        super.onStartListening()
        syncTile(Tunnel.state.value)
        listenJob?.cancel()
        listenJob = scope.launch {
            Tunnel.state.collect { syncTile(it) }
        }
    }

    override fun onStopListening() {
        listenJob?.cancel()
        listenJob = null
        super.onStopListening()
    }

    override fun onClick() {
        super.onClick()
        val session = Tunnel.state.value
        if (session.node != 0L) {
            startService(Intent(this, Tunnel::class.java).setAction("STOP"))
            return
        }
        if (VpnService.prepare(this) != null) {
            openApp()
            return
        }
        val targetNode = runCatching {
            Core.selectedNode().takeIf { it > 0L } ?: Core.nodes().firstOrNull()?.id ?: 0L
        }.getOrDefault(0L)
        if (targetNode <= 0L) {
            openApp()
            return
        }
        startForegroundService(Intent(this, Tunnel::class.java).putExtra("node", targetNode))
    }

    private fun syncTile(session: Session) {
        val tile = qsTile ?: return
        tile.label = "dit"
        tile.state = when {
            session.ready -> Tile.STATE_ACTIVE
            session.node != 0L -> Tile.STATE_ACTIVE
            else -> Tile.STATE_INACTIVE
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            tile.subtitle = when {
                session.stopping -> "断开中"
                session.ready -> "已连接"
                session.node != 0L -> "连接中"
                else -> "未连接"
            }
        }
        tile.updateTile()
    }

    private fun openApp() {
        val intent = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            val pending = PendingIntent.getActivity(this, 0, intent, PendingIntent.FLAG_IMMUTABLE)
            startActivityAndCollapse(pending)
        } else {
            @Suppress("DEPRECATION")
            startActivityAndCollapse(intent)
        }
    }
}
