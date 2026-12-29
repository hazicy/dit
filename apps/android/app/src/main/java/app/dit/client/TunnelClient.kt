package app.dit.client

import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.ServiceConnection
import android.os.Build
import android.os.IBinder
import android.os.Parcel

object TunnelClient {
    @Volatile private var binder: IBinder? = null

    private val connection = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, service: IBinder?) {
            binder = service
            syncStateFromRemote()
        }

        override fun onServiceDisconnected(name: ComponentName?) {
            binder = null
        }
    }

    fun init(context: Context) {
        val app = context.applicationContext
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(ctx: Context?, intent: Intent?) {
                if (intent?.action != Tunnel.ACTION_STATE_CHANGED) return
                val session = Session(
                    node = intent.getLongExtra("node", 0L),
                    ready = intent.getBooleanExtra("ready", false),
                    error = intent.getStringExtra("error"),
                    stopping = intent.getBooleanExtra("stopping", false)
                )
                Tunnel.state.value = session
                if (session.node != 0L && binder == null) {
                    bind(app)
                }
            }
        }
        val filter = IntentFilter(Tunnel.ACTION_STATE_CHANGED)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            app.registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED)
        } else {
            @Suppress("DEPRECATION")
            app.registerReceiver(receiver, filter)
        }
        bind(app)
    }

    private fun bind(context: Context) {
        val intent = Intent(context, Tunnel::class.java).setAction(Tunnel.ACTION_CONTROL)
        runCatching { context.bindService(intent, connection, Context.BIND_AUTO_CREATE) }
    }

    private fun syncStateFromRemote() {
        val remote = binder ?: return
        val data = Parcel.obtain()
        val reply = Parcel.obtain()
        try {
            if (remote.transact(Tunnel.CODE_STATE, data, reply, 0)) {
                val node = reply.readLong()
                val ready = reply.readInt() != 0
                val error = reply.readString()
                val stopping = reply.readInt() != 0
                Tunnel.state.value = Session(node = node, ready = ready, error = error, stopping = stopping)
            }
        } catch (_: Throwable) {
        } finally {
            data.recycle()
            reply.recycle()
        }
    }

    fun invokeIfActive(request: String): String? {
        if (!Tunnel.state.value.ready) return null
        val remote = binder ?: return null
        val data = Parcel.obtain()
        val reply = Parcel.obtain()
        return try {
            data.writeString(request)
            if (remote.transact(Tunnel.CODE_INVOKE, data, reply, 0)) reply.readString() else null
        } catch (_: Throwable) {
            null
        } finally {
            data.recycle()
            reply.recycle()
        }
    }
}
