import SwiftUI
import WebKit
import UIKit

struct MasterWebView: UIViewRepresentable {
    let url: URL
    let token: String

    func makeCoordinator() -> Coordinator {
        Coordinator()
    }

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.allowsInlineMediaPlayback = true
        config.defaultWebpagePreferences.allowsContentJavaScript = true

        let bridgePayload: [String: String] = [
            "baseUrl": url.absoluteString,
            "token": token,
            "platform": "ios",
            "role": "master"
        ]
        if let data = try? JSONSerialization.data(withJSONObject: bridgePayload),
           let json = String(data: data, encoding: .utf8) {
            let script = WKUserScript(
                source: "window.__RELAYMESH_MOBILE_BRIDGE__ = \(json);",
                injectionTime: .atDocumentStart,
                forMainFrameOnly: true
            )
            config.userContentController.addUserScript(script)
        }
        config.userContentController.add(context.coordinator, name: "copyText")

        let webView = WKWebView(frame: .zero, configuration: config)
        webView.isOpaque = false
        webView.backgroundColor = UIColor(red: 9/255, green: 13/255, blue: 22/255, alpha: 1)
        webView.scrollView.backgroundColor = webView.backgroundColor
        webView.scrollView.bounces = false
        webView.scrollView.contentInsetAdjustmentBehavior = .automatic
        webView.navigationDelegate = context.coordinator
        webView.load(URLRequest(url: url))
        return webView
    }

    func updateUIView(_ uiView: WKWebView, context: Context) {}

    final class Coordinator: NSObject, WKNavigationDelegate, WKScriptMessageHandler {
        func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
            guard let host = navigationAction.request.url?.host else {
                decisionHandler(.allow)
                return
            }
            if host == "127.0.0.1" || host == "localhost" {
                decisionHandler(.allow)
            } else {
                decisionHandler(.cancel)
            }
        }

        func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
            if message.name == "copyText", let text = message.body as? String {
                UIPasteboard.general.string = text
            }
        }
    }
}
