package com.relaymesh.master

import android.annotation.SuppressLint
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Color
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.webkit.JavascriptInterface
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.OnBackPressedCallback
import androidx.appcompat.app.AppCompatActivity
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import org.json.JSONObject

class MainActivity : AppCompatActivity() {

    private lateinit var webView: WebView
    private val handler = Handler(Looper.getMainLooper())
    private var loaded = false

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        window.statusBarColor = Color.TRANSPARENT
        window.navigationBarColor = Color.TRANSPARENT

        MasterCoreService.ensureStarted(this)

        webView = WebView(this).apply {
            setBackgroundColor(Color.parseColor("#090D16"))
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.databaseEnabled = true
            settings.mediaPlaybackRequiresUserGesture = false
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            addJavascriptInterface(NativeClipboardBridge(this@MainActivity), "RelayMeshNative")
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

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (webView.canGoBack()) {
                    webView.goBack()
                } else {
                    moveTaskToBack(true)
                }
            }
        })

        waitForBridgeAndLoad()
    }

    private fun waitForBridgeAndLoad() {
        val url = MasterCoreService.bridgeUrl
        val token = MasterCoreService.sessionToken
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
        val baseUrl = MasterCoreService.bridgeUrl
        val token = MasterCoreService.sessionToken
        if (baseUrl.isEmpty() || token.isEmpty()) return
        val payload = JSONObject().apply {
            put("baseUrl", baseUrl)
            put("token", token)
            put("platform", "android")
            put("role", "master")
        }.toString()
        val js = "window.__RELAYMESH_MOBILE_BRIDGE__ = $payload; window.dispatchEvent(new Event('relaymesh:bridge-ready'));"
        webView.evaluateJavascript(js, null)
    }

    override fun onDestroy() {
        handler.removeCallbacksAndMessages(null)
        webView.destroy()
        super.onDestroy()
    }

    private class NativeClipboardBridge(private val ctx: Context) {
        @JavascriptInterface
        fun copyText(text: String) {
            val cm = ctx.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return
            cm.setPrimaryClip(ClipData.newPlainText("RelayMesh", text))
        }
    }
}
