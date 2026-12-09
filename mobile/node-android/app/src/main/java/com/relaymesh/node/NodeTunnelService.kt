package com.relaymesh.node

import android.app.Activity
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.graphics.Bitmap
import android.graphics.PixelFormat
import android.hardware.display.DisplayManager
import android.hardware.display.VirtualDisplay
import android.media.ImageReader
import android.media.projection.MediaProjection
import android.media.projection.MediaProjectionManager
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.IBinder
import androidx.core.app.NotificationCompat
import nodecore.NodeCore
import nodecore.NodeEventListener
import nodecore.Nodecore
import nodecore.ScreenCaptureHook
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileOutputStream

class NodeTunnelService : Service() {

    companion object {
        private const val CHANNEL_ID = "relaymesh_node_tunnel"
        private const val NOTIF_ID = 2001
        const val ACTION_STOP = "com.relaymesh.node.ACTION_STOP"
        const val ACTION_START_PROJECTION = "com.relaymesh.node.ACTION_START_PROJECTION"
        const val ACTION_STOP_PROJECTION = "com.relaymesh.node.ACTION_STOP_PROJECTION"
        const val EXTRA_RESULT_CODE = "result_code"
        const val EXTRA_RESULT_DATA = "result_data"

        @Volatile
        var coreInstance: NodeCore? = null
            private set

        @Volatile
        var bridgeUrl: String = ""
            private set

        @Volatile
        var sessionToken: String = ""
            private set

        @Volatile
        var onScreenCaptureRequested: ((Boolean) -> Unit)? = null

        fun ensureStarted(context: Context) {
            val intent = Intent(context, NodeTunnelService::class.java)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }
    }

    private var mediaProjection: MediaProjection? = null
    private var virtualDisplay: VirtualDisplay? = null
    private var imageReader: ImageReader? = null
    private var captureThread: HandlerThread? = null
    private var lastFrameMs: Long = 0

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel()
        startForegroundSafe(false, "正在启动独立 Node 后台服务...")
        startGoCore()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopScreenCapture()
                stopGoCore()
                stopForeground(STOP_FOREGROUND_REMOVE)
                stopSelf()
                return START_NOT_STICKY
            }
            ACTION_START_PROJECTION -> {
                val resultCode = intent.getIntExtra(EXTRA_RESULT_CODE, Activity.RESULT_CANCELED)
                val resultData: Intent? = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    intent.getParcelableExtra(EXTRA_RESULT_DATA, Intent::class.java)
                } else {
                    @Suppress("DEPRECATION")
                    intent.getParcelableExtra(EXTRA_RESULT_DATA)
                }
                if (resultCode == Activity.RESULT_OK && resultData != null) {
                    startScreenCapture(resultCode, resultData)
                }
            }
            ACTION_STOP_PROJECTION -> {
                stopScreenCapture()
            }
        }
        startGoCore()
        return START_STICKY
    }

    override fun onDestroy() {
        stopScreenCapture()
        stopGoCore()
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    @Synchronized
    private fun startGoCore() {
        if (coreInstance != null && bridgeUrl.isNotEmpty()) return
        val dataDir = File(filesDir, "relaymesh-node").apply { mkdirs() }
        val webDir = extractWebAssets()
        val core = Nodecore.newNodeCore()
        val abi = Build.SUPPORTED_ABIS.firstOrNull() ?: "arm64"
        val arch = when {
            abi.contains("arm64") -> "arm64"
            abi.contains("armeabi") -> "arm"
            abi.contains("x86_64") -> "amd64"
            else -> "arm64"
        }
        val model = "${Build.MANUFACTURER} ${Build.MODEL}".trim()
        core.configurePlatform("android", arch, model)

        core.setScreenCaptureHook(object : ScreenCaptureHook {
            override fun requestScreenCapture(enable: Boolean) {
                if (!enable) {
                    stopScreenCapture()
                } else {
                    onScreenCaptureRequested?.invoke(true)
                }
            }
        })

        core.setEventListener(object : NodeEventListener {
            override fun onStatsUpdated(statsJSON: String?) {
                if (statsJSON.isNullOrBlank()) return
                try {
                    val obj = JSONObject(statsJSON)
                    val connected = obj.optBoolean("connected", false)
                    val rtt = obj.optLong("rttMs", 0)
                    val relay = obj.optString("relayAddr", "")
                    val text = if (connected) {
                        "已在线 · $relay · ${rtt}ms"
                    } else if (relay.isNotEmpty()) {
                        "待连接 · $relay"
                    } else {
                        "独立后台就绪 · 请配置连接"
                    }
                    getSystemService(NotificationManager::class.java)
                        ?.notify(NOTIF_ID, buildNotification(text))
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

    private fun startScreenCapture(resultCode: Int, data: Intent) {
        stopScreenCapture()
        startForegroundSafe(true, "屏幕共享已开启 · 实时画面授权中")
        val mgr = getSystemService(Context.MEDIA_PROJECTION_SERVICE) as MediaProjectionManager
        val proj = mgr.getMediaProjection(resultCode, data) ?: return
        mediaProjection = proj

        val dm = resources.displayMetrics
        val targetW = minOf(dm.widthPixels, 720)
        val scale = targetW.toFloat() / dm.widthPixels.toFloat()
        val targetH = (dm.heightPixels * scale).toInt().coerceAtLeast(320)

        val thread = HandlerThread("RelayMeshScreenCap").apply { start() }
        captureThread = thread
        val handler = Handler(thread.looper)

        val reader = ImageReader.newInstance(targetW, targetH, PixelFormat.RGBA_8888, 2)
        imageReader = reader
        reader.setOnImageAvailableListener({ r ->
            val now = System.currentTimeMillis()
            val img = r.acquireLatestImage() ?: return@setOnImageAvailableListener
            try {
                if (now - lastFrameMs < 180) return@setOnImageAvailableListener
                lastFrameMs = now
                val plane = img.planes[0]
                val buf = plane.buffer
                val pixelStride = plane.pixelStride
                val rowStride = plane.rowStride
                val rowPadding = rowStride - pixelStride * targetW
                val bmp = Bitmap.createBitmap(
                    targetW + rowPadding / pixelStride,
                    targetH,
                    Bitmap.Config.ARGB_8888
                )
                bmp.copyPixelsFromBuffer(buf)
                val cropped = Bitmap.createBitmap(bmp, 0, 0, targetW, targetH)
                bmp.recycle()
                val out = ByteArrayOutputStream()
                cropped.compress(Bitmap.CompressFormat.JPEG, 60, out)
                cropped.recycle()
                coreInstance?.pushScreenFrame(out.toByteArray(), targetW.toLong(), targetH.toLong())
            } catch (_: Exception) {
            } finally {
                img.close()
            }
        }, handler)

        virtualDisplay = proj.createVirtualDisplay(
            "RelayMeshNodeScreen",
            targetW,
            targetH,
            dm.densityDpi,
            DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR,
            reader.surface,
            null,
            handler
        )
        coreInstance?.setScreenCaptureActive(true)
    }

    private fun stopScreenCapture() {
        try { virtualDisplay?.release() } catch (_: Exception) {}
        try { imageReader?.close() } catch (_: Exception) {}
        try { mediaProjection?.stop() } catch (_: Exception) {}
        try { captureThread?.quitSafely() } catch (_: Exception) {}
        virtualDisplay = null
        imageReader = null
        mediaProjection = null
        captureThread = null
        coreInstance?.setScreenCaptureActive(false)
    }

    private fun startForegroundSafe(withMediaProjection: Boolean, text: String) {
        val notif = buildNotification(text)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val type = if (withMediaProjection) {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC or ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION
            } else {
                ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC
            }
            startForeground(NOTIF_ID, notif, type)
        } else {
            startForeground(NOTIF_ID, notif)
        }
    }

    private fun extractWebAssets(): File {
        val targetRoot = File(cacheDir, "node-web-assets")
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
                "RelayMesh Node 后台隧道服务",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "独立托管节点端 TLS 1.3 反向隧道与动态连接密钥权限守卫"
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
        val stopIntent = Intent(this, NodeTunnelService::class.java).apply { action = ACTION_STOP }
        val stopPending = PendingIntent.getService(
            this, 1, stopIntent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_sys_upload_done)
            .setContentTitle("RelayMesh Node 后台服务")
            .setContentText(content)
            .setOngoing(true)
            .setContentIntent(openPending)
            .addAction(0, "停止服务", stopPending)
            .build()
    }
}
