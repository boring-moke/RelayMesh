package com.relaymesh.master

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import mastercore.EventListener
import mastercore.MasterCore
import mastercore.Mastercore
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream

class MasterCoreService : Service() {

    companion object {
        private const val CHANNEL_ID = "relaymesh_master_core"
        private const val NOTIF_ID = 1001
        const val ACTION_STOP = "com.relaymesh.master.ACTION_STOP"

        @Volatile
        var coreInstance: MasterCore? = null
            private set

        @Volatile
        var bridgeUrl: String = ""
            private set

        @Volatile
        var sessionToken: String = ""
            private set

        fun ensureStarted(context: Context) {
            val intent = Intent(context, MasterCoreService::class.java)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }
    }

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel()
        startForeground(NOTIF_ID, buildNotification("正在启动总控引擎..."))
        startGoCore()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopGoCore()
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return START_NOT_STICKY
        }
        startGoCore()
        return START_STICKY
    }

    override fun onDestroy() {
        stopGoCore()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    @Synchronized
    private fun startGoCore() {
        if (coreInstance != null && bridgeUrl.isNotEmpty()) return
        val dataDir = File(filesDir, "relaymesh-master").apply { mkdirs() }
        val webDir = extractWebAssets()
        val core = Mastercore.newMasterCore()
        core.setEventListener(object : EventListener {
            override fun onStateChanged(statusJSON: String?) {
                if (statusJSON.isNullOrBlank()) return
                try {
                    val obj = JSONObject(statusJSON)
                    val connected = obj.optBoolean("relayConnected", false)
                    val online = obj.optInt("onlineNodes", 0)
                    val total = obj.optInt("totalNodes", 0)
                    val text = if (connected) {
                        "已连接中继 · 在线节点 $online/$total"
                    } else {
                        "待连接中继服务器"
                    }
                    val nm = getSystemService(NotificationManager::class.java)
                    nm?.notify(NOTIF_ID, buildNotification(text))
                } catch (_: Exception) {
                }
            }
        })
        val url = core.start(dataDir.absolutePath, webDir.absolutePath)
        coreInstance = core
        bridgeUrl = url
        sessionToken = core.sessionToken()
    }

    @Synchronized
    private fun stopGoCore() {
        try {
            coreInstance?.stop()
        } catch (_: Exception) {
        }
        coreInstance = null
        bridgeUrl = ""
        sessionToken = ""
    }

    private fun extractWebAssets(): File {
        val targetRoot = File(cacheDir, "master-web-assets")
        copyAssetDir("web", targetRoot)
        return targetRoot
    }

    private fun copyAssetDir(assetPath: String, destDir: File) {
        val list = assets.list(assetPath) ?: return
        if (list.isEmpty()) {
            destDir.parentFile?.mkdirs()
            assets.open(assetPath).use { input ->
                FileOutputStream(destDir).use { output -> input.copyTo(output) }
            }
            return
        }
        destDir.mkdirs()
        for (child in list) {
            copyAssetDir("$assetPath/$child", File(destDir, child))
        }
    }

    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val ch = NotificationChannel(
                CHANNEL_ID,
                "RelayMesh 总控服务",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "保持总控端 TLS 1.3 加密通道与远程控制会话活跃"
            }
            getSystemService(NotificationManager::class.java)?.createNotificationChannel(ch)
        }
    }

    private fun buildNotification(content: String): Notification {
        val openIntent = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP
        }
        val openPending = PendingIntent.getActivity(
            this, 0, openIntent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        val stopIntent = Intent(this, MasterCoreService::class.java).apply { action = ACTION_STOP }
        val stopPending = PendingIntent.getService(
            this, 1, stopIntent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_sys_data_bluetooth)
            .setContentTitle("RelayMesh Master")
            .setContentText(content)
            .setOngoing(true)
            .setContentIntent(openPending)
            .addAction(0, "断开停止", stopPending)
            .build()
    }
}
