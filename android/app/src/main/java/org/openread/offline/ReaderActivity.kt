package org.openread.offline

import android.annotation.SuppressLint
import android.net.Uri
import android.os.Bundle
import android.view.Gravity
import android.webkit.CookieManager
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import org.json.JSONObject
import java.io.ByteArrayInputStream
import kotlin.concurrent.thread

class ReaderActivity : ComponentActivity() {
    private lateinit var container: FrameLayout
    private var web: WebView? = null
    private var files: ValueCallback<Array<Uri>>? = null
    private var backPending = false
    private var origin: Uri? = null

    private val filePicker = registerForActivityResult(ActivityResultContracts.OpenDocument()) { result ->
        files?.onReceiveValue(result?.takeIf { it.scheme == "content" }?.let { arrayOf(it) })
        files = null
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        container = FrameLayout(this)
        setContentView(container)
        ViewCompat.setOnApplyWindowInsetsListener(container) { view, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            insets
        }
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                val view = web
                if (view == null || !isLocal(view.url?.let(Uri::parse))) {
                    systemBack()
                    return
                }
                if (backPending) return
                backPending = true
                view.evaluateJavascript("window.__openReadBack?.() === true") { handled ->
                    backPending = false
                    if (isDestroyed || handled == "true") return@evaluateJavascript
                    if (view.canGoBack()) view.goBack() else systemBack()
                }
            }

            private fun systemBack() {
                isEnabled = false
                onBackPressedDispatcher.onBackPressed()
                isEnabled = true
            }
        })
        startReader()
    }

    private fun startReader() {
        showStatus("正在准备本机书库和词典…")
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            showStatus("请更新 Android System WebView 后重试。", retry = true)
            return
        }
        val context = applicationContext
        thread(name = "OpenRead startup") {
            val reader = runCatching { ReaderRuntime.start(context) }
            runOnUiThread {
                if (!isDestroyed && !isFinishing) {
                    reader.fold(::openReader) { failure ->
                        showStatus(failure.localizedMessage ?: "无法启动本机阅读器。", retry = true)
                    }
                }
            }
        }
    }

    private fun showStatus(text: String, retry: Boolean = false) {
        val status = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setPadding(24, 24, 24, 24)
            addView(TextView(context).apply { this.text = text })
            if (retry) addView(Button(context).apply {
                this.text = "重试"
                setOnClickListener { startReader() }
            })
        }
        container.removeAllViews()
        container.addView(status, FrameLayout.LayoutParams(-1, -1))
    }

    private fun isLocal(url: Uri?): Boolean {
        val expected = origin ?: return false
        return url != null && url.scheme == expected.scheme && url.encodedAuthority == expected.encodedAuthority
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun openReader(reader: RunningReader) {
        val address = reader.server.origin()
        origin = Uri.parse(address)
        val view = WebView(this).apply {
            settings.javaScriptEnabled = true
            settings.allowFileAccess = false
            settings.mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            settings.setSupportMultipleWindows(false)
            CookieManager.getInstance().setAcceptCookie(false)
            webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean =
                    !request.isForMainFrame || !isLocal(request.url)

                override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? =
                    if (isLocal(request.url)) null else WebResourceResponse(
                        "text/plain", "UTF-8", 403, "Forbidden", emptyMap(), ByteArrayInputStream(byteArrayOf()),
                    )
            }
            webChromeClient = object : WebChromeClient() {
                override fun onShowFileChooser(
                    webView: WebView,
                    callback: ValueCallback<Array<Uri>>,
                    params: FileChooserParams,
                ): Boolean {
                    if (!isLocal(webView.url?.let(Uri::parse))) {
                        callback.onReceiveValue(null)
                        return true
                    }
                    files?.onReceiveValue(null)
                    files = callback
                    try {
                        filePicker.launch(arrayOf("application/epub+zip", "application/octet-stream", "application/zip"))
                    } catch (_: android.content.ActivityNotFoundException) {
                        files = null
                        callback.onReceiveValue(null)
                    }
                    return true
                }
            }
        }
        val token = JSONObject.quote(reader.server.token())
        WebViewCompat.addDocumentStartJavaScript(
            view,
            "if (window === window.top) Object.defineProperty(window, '__openReadApiToken', {value: $token});",
            setOf(address),
        )
        web = view
        container.removeAllViews()
        container.addView(view, FrameLayout.LayoutParams(-1, -1))
        view.loadUrl("$address/")
        reader.dictionaryWarning?.let { Toast.makeText(this, it, Toast.LENGTH_LONG).show() }
    }

    override fun onPause() {
        if (isLocal(web?.url?.let(Uri::parse))) {
            web?.evaluateJavascript("document.dispatchEvent(new Event('openread-background'))", null)
        }
        super.onPause()
    }

    override fun onDestroy() {
        files?.onReceiveValue(null)
        files = null
        web?.let { view -> container.removeView(view); view.destroy() }
        web = null
        super.onDestroy()
    }
}
