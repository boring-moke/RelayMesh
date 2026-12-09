package com.relaymesh.node

import android.annotation.SuppressLint
import android.app.Activity
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.media.projection.MediaProjectionManager
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.webkit.JavascriptInterface
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import org.json.JSONObject

class MainActivity : AppCompatActivity() {

    private lateinit var webView: WebView
    private val handler = Handler(Looper.getMainLooper())
    private var loaded = false

    private val screenCapLauncher = registerForActivityResult(
        ActivityResultContracts.StartActivityForResult()
    ) { res ->
        if (res.resultCode == Activity.RESULT_OK && res.data != null) {
            val svc = Intent(this, NodeTunnelService::class.java).apply {
                action = NodeTunnelService.ACTION_START_PROJECTION
                putExtra(NodeTunnelService.EXTRA_RESULT_CODE, res.resultCode)
                putExtra(NodeTunnelService.EXTRA_RESULT_DATA, res.data)
            }
            startService(svc)
        } else {
            NodeTunnelService.coreInstance?.setScreenCaptureActive(false)
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        window.statusBarColor = Color.TRANSPARENT
        window.navigationBarColor = Color.TRANSPARENT

        NodeTunnelService.ensureStarted(this)
        NodeTunnelService.onScreenCaptureRequested = { enable ->
            runOnUiThread {
                if (enable) {
                    val mgr = getSystemService(Context.MEDIA_PROJECTION_SERVICE) as MediaProjectionManager
                    screenCapLauncher.launch(mgr.createScreenCaptureIntent())
                }
            }
        }

        webView = WebView(this).apply {
            setBackgroundColor(Color.parseColor("#090D16"))
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.databaseEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            addJavascriptInterface(NativeNodeBridge(this@MainActivity), "RelayMeshNative")
            webChromeClient = WebChromeClient()
            webViewClient = object : WebViewClient() {
                override fun onPageStarted(view: WebView?, url: String?, favicon: android.graphics.Bitmap?) {
                    super.onPageStarted(view, url, favicon)
                    injectBridgeScript()
                }

                override fun onPageFinished(view: WebView?, url: String?) {
                    super.onPageFinished(view, url)
                    injectBridgeScript()
                }

                override fun shouldOverrideUrlLoading(view: WebView?, request: WebResourceRequest?): Boolean {
                    val uri = request?.url ?: return false
                    return uri.host != "127.0.0.1" && uri.host != "localhost"
                }
            }
        }

        ViewCompat.setOnApplyWindowInsetsListener(webView) { v, insets ->
            val sys = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.ime())
            v.setPadding(sys.left, sys.top, sys.right, sys.bottom)
            insets
        }

        setContentView(webView)
        handleIncomingDeepLink(intent)

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (webView.canGoBack()) {
                    webView.goBack()
                } else {
                    // Closing UI keeps NodeTunnelService alive in background!
                    moveTaskToBack(true)
                }
            }
        })

        waitForBridgeAndLoad()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIncomingDeepLink(intent)
    }

    private fun handleIncomingDeepLink(intent: Intent?) {
        val uri = intent?.data ?: return
        if (uri.scheme == "relaymesh") {
            val raw = uri.toString()
            handler.postDelayed({
                try {
                    NodeTunnelService.coreInstance?.importQuickJoin(raw)
                } catch (_: Exception) {
                }
            }, 400)
        }
    }

    private fun waitForBridgeAndLoad() {
        val url = NodeTunnelService.bridgeUrl
        val token = NodeTunnelService.sessionToken
        if (url.isNotEmpty() && token.isNotEmpty()) {
            if (!loaded) {
                loaded = true
                webView.loadUrl(url)
            }
            return
        }
        handler.postDelayed({ waitForBridgeAndLoad() }, 150)
    }

    private fun injectBridgeScript() {
        val baseUrl = NodeTunnelService.bridgeUrl
        val token = NodeTunnelService.sessionToken
        if (baseUrl.isEmpty() || token.isEmpty()) return
        val payload = JSONObject().apply {
            put("baseUrl", baseUrl)
            put("token", token)
            put("platform", "android")
            put("role", "node")
        }.toString()
        val js = "window.__RELAYMESH_MOBILE_BRIDGE__ = $payload; window.dispatchEvent(new Event('relaymesh:bridge-ready'));"
        webView.evaluateJavascript(js, null)
    }

    override fun onDestroy() {
        handler.removeCallbacksAndMessages(null)
        NodeTunnelService.onScreenCaptureRequested = null
        webView.destroy()
        super.onDestroy()
    }

    private class NativeNodeBridge(private val ctx: Context) {
        @JavascriptInterface
        fun copyText(text: String) {
            val cm = ctx.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return
            cm.setPrimaryClip(ClipData.newPlainText("RelayMesh", text))
        }
    }
}
