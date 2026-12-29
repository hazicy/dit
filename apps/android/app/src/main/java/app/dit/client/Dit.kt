package app.dit.client

import android.app.Application
import app.dit.client.store.Core

class Dit : Application() {
    override fun onCreate() {
        super.onCreate()
        Core.open(filesDir.absolutePath)
        if (!getProcessName().endsWith(":bg")) {
            TunnelClient.init(this)
        }
    }
}
