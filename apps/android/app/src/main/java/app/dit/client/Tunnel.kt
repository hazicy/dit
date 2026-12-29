package app.dit.client

import android.app.*
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Binder
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Parcel
import android.os.ParcelFileDescriptor
import app.dit.client.store.Core
import kotlinx.coroutines.flow.MutableStateFlow
import mobile.Mobile
import java.util.concurrent.Executors

data class Session(val node: Long = 0, val ready: Boolean = false, val error: String? = null, val stopping: Boolean = false)

class Tunnel : VpnService() {
    companion object {
        const val ACTION_CONTROL = "app.dit.client.TUNNEL_CONTROL"
        const val ACTION_STATE_CHANGED = "app.dit.client.TUNNEL_STATE"
        const val CODE_INVOKE = IBinder.FIRST_CALL_TRANSACTION
        const val CODE_STOP = IBinder.FIRST_CALL_TRANSACTION + 1
        const val CODE_STATE = IBinder.FIRST_CALL_TRANSACTION + 2

        val state = MutableStateFlow(Session())
        private val worker = Executors.newSingleThreadExecutor()
        @Volatile private var activeInstance: Tunnel? = null

        fun requestStop() {
            activeInstance?.finishSession()
        }
    }

    private val controlBinder = object : Binder() {
        override fun onTransact(code: Int, data: Parcel, reply: Parcel?, flags: Int): Boolean {
            when (code) {
                CODE_INVOKE -> {
                    val req = data.readString() ?: ""
                    val res = Core.invokeRaw(req)
                    reply?.writeString(res)
                    return true
                }
                CODE_STOP -> {
                    requestStop()
                    return true
                }
                CODE_STATE -> {
                    val s = state.value
                    reply?.writeLong(s.node)
                    reply?.writeInt(if (s.ready) 1 else 0)
                    reply?.writeString(s.error)
                    reply?.writeInt(if (s.stopping) 1 else 0)
                    return true
                }
            }
            return super.onTransact(code, data, reply, flags)
        }
    }

    override fun onBind(intent: Intent?): IBinder? =
        if (intent?.action == ACTION_CONTROL) controlBinder else super.onBind(intent)

    private fun publishState(session: Session) {
        state.value = session
        sendBroadcast(
            Intent(ACTION_STATE_CHANGED)
                .setPackage(packageName)
                .putExtra("node", session.node)
                .putExtra("ready", session.ready)
                .putExtra("error", session.error)
                .putExtra("stopping", session.stopping)
        )
    }
    private var tun: ParcelFileDescriptor? = null
    private val main = Handler(Looper.getMainLooper())
    private var ownsSession = false
    @Volatile private var closing = false

    @Synchronized override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == "STOP") {
            if (ownsSession) finishSession() else stopSelf(startId)
            return START_NOT_STICKY
        }
        val explicit = intent?.getLongExtra("node", 0L) ?: 0L
        val node = if (explicit > 0L) {
            explicit
        } else {
            runCatching {
                Core.selectedNode().takeIf { it > 0L } ?: Core.nodes().firstOrNull()?.id ?: 0L
            }.getOrDefault(0L)
        }
        if (node <= 0L) {
            stopSelf(startId)
            return START_NOT_STICKY
        }
        if (closing || state.value.node != 0L) return START_STICKY
        ownsSession = true
        activeInstance = this
        publishState(Session(node))
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(NotificationChannel("vpn","VPN 连接",NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this,0,Intent(this,MainActivity::class.java),PendingIntent.FLAG_IMMUTABLE)
        val stop = PendingIntent.getService(this,1,Intent(this,Tunnel::class.java).setAction("STOP"),PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
        val notice = Notification.Builder(this,"vpn").setSmallIcon(R.drawable.ic_dit)
            .setContentTitle("dit VPN").setContentText("正在建立隧道").setOngoing(true)
            .setContentIntent(open).addAction(Notification.Action.Builder(null,"断开",stop).build())
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(10, notice.build(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SYSTEM_EXEMPTED)
        } else {
            startForeground(10, notice.build())
        }
        worker.execute {
            try {
                if (closing) return@execute
                val device = Builder().setSession("dit").setMtu(Mobile.TunMTU.toInt())
                    .addAddress(Mobile.TunIPv4Address, Mobile.TunIPv4Prefix.toInt())
                    .addAddress(Mobile.TunIPv6Address, Mobile.TunIPv6Prefix.toInt())
                    .addRoute("0.0.0.0",0).addRoute("::",0)
                    .addDnsServer(Mobile.TunDNS).addDisallowedApplication(packageName)
                    .establish() ?: error("VPN 授权失效")
                tun = device
                Core.start(device.fd, node)
                main.post { if (!closing && ownsSession) {
                    publishState(Session(node, true))
                    manager.notify(10,notice.setContentText("VPN 隧道已建立").build())
                } }
            } catch (e: Exception) {
                finishSession(e.message ?: "无法启动 VPN")
            }
        }
        return START_STICKY
    }

    @Synchronized private fun finishSession(message: String? = null) {
        if (closing || !ownsSession) return
        closing = true
        publishState(state.value.copy(ready = false, stopping = true))
        worker.execute {
            try { Core.stop() } finally {
                runCatching { tun?.close() }
                tun = null
                main.post {
                    // Android can keep a VpnService bound after stopSelf.
                    if (activeInstance === this) activeInstance = null
                    ownsSession = false
                    stopForeground(STOP_FOREGROUND_REMOVE)
                    stopSelf()
                    closing = false
                    publishState(Session(error = message))
                }
            }
        }
    }

    override fun onTaskRemoved(rootIntent: Intent?) {}
    override fun onRevoke() = finishSession("VPN 授权已撤销")
    override fun onDestroy() {
        finishSession()
        super.onDestroy()
    }
}
