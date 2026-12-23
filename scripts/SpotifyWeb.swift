import AppKit
import WebKit

// The helper owns an isolated WebKit profile. Its pipe carries only fixed commands
// and state changes. No site data, URLs or page text cross the process boundary.
#if WEB_TEST
let base = "http://127.0.0.1:" + CommandLine.arguments[2]
let home = URL(string: base + "/")!
let statusPage = URL(string: base + "/en/status")!
let library = URL(string: base + "/collection/playlists")!
let interval: TimeInterval = 4
#else
let home = URL(string: "https://accounts.spotify.com/")!
let statusPage = URL(string: "https://accounts.spotify.com/en/status")!
let library = URL(string: "https://open.spotify.com/collection/playlists")!
let interval: TimeInterval = 1800
#endif

@MainActor
final class SpotifyWeb: NSObject, NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate {
    let store: WKWebsiteDataStore
    var window: NSWindow?
    var page: WKWebView?
    var probe: WKWebView?
    var verified = false
    var clearing = false
    var refresh: Timer?
    var observation: NSKeyValueObservation?

    init(_ id: UUID) {
        store = WKWebsiteDataStore(forIdentifier: id)
    }

    func report(_ event: String) {
        FileHandle.standardOutput.write(Data((event + "\n").utf8))
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)
        let menu = NSMenu()
        let edit = NSMenu(title: "编辑")
        for (title, action, key) in [("剪切", "cut:", "x"), ("复制", "copy:", "c"),
                                      ("粘贴", "paste:", "v"), ("全选", "selectAll:", "a")] {
            edit.addItem(withTitle: title, action: Selector(action), keyEquivalent: key)
        }
        menu.addItem(withTitle: "编辑", action: nil, keyEquivalent: "").submenu = edit
        NSApp.mainMenu = menu
        DispatchQueue.global().async {
            while let command = readLine() {
                DispatchQueue.main.async { self.command(command) }
            }
            DispatchQueue.main.async { NSApp.terminate(nil) }
        }
    }

    func view() -> WKWebView {
        let config = WKWebViewConfiguration()
        config.websiteDataStore = store
        let web = WKWebView(frame: NSRect(x: 0, y: 0, width: 580, height: 720), configuration: config)
        web.navigationDelegate = self
        web.uiDelegate = self
        return web
    }

    func command(_ action: String) {
        guard !clearing else { return }
        switch action {
        case "show":
            if let existing = window {
                existing.makeKeyAndOrderFront(nil)
                NSApp.activate(ignoringOtherApps: true)
                if verified { showLibrary(); check() } else if probe == nil { check() }
                return
            }
            let win = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 580, height: 750),
                               styleMask: [.titled, .closable, .resizable, .miniaturizable],
                               backing: .buffered, defer: false)
            win.isReleasedWhenClosed = false
            win.title = "Music · Spotify"
            win.delegate = self
            win.minSize = NSSize(width: 380, height: 460)
            let web = view()
            page = web
            window = win
            win.contentView = web
            win.center()
            web.allowsBackForwardNavigationGestures = true
            observation = web.observe(\.url, options: [.new]) { [weak self] web, _ in
                DispatchQueue.main.async { self?.locationChanged(web) }
            }
            win.makeKeyAndOrderFront(nil)
            NSApp.activate(ignoringOtherApps: true)
            if verified { showLibrary(); check() }
            else { web.load(URLRequest(url: home)) }
        case "check": check()
        case "close": window?.close()
        case "clear":
            clearing = true
            refresh?.invalidate()
            probe?.stopLoading()
            probe = nil
            window?.close()
            store.removeData(ofTypes: WKWebsiteDataStore.allWebsiteDataTypes(), modifiedSince: .distantPast) {
                self.report("cleared")
                NSApp.terminate(nil)
            }
        default: break
        }
    }

    func windowWillClose(_ notification: Notification) {
        observation = nil
        page?.stopLoading()
        page = nil
        window = nil
        if !clearing { report("closed") }
    }

    func showLibrary() {
        guard let win = window, let page = page else { return }
        if win.frame.width < 900 {
            win.setContentSize(NSSize(width: 1060, height: 730))
            win.center()
        }
        page.load(URLRequest(url: library))
    }

    func locationChanged(_ web: WKWebView) {
        guard web === page, let url = web.url else { return }
        window?.title = "Music · " + (url.host ?? "Spotify")
        if !verified && (url.host == "www.spotify.com" && url.path.contains("/account/") ||
                         url.host == "open.spotify.com") { check() }
        if url.host == home.host {
            if url.path.hasSuffix("/status") { check() }
            if url.path.hasSuffix("/login") && verified {
                verified = false
                refresh?.invalidate()
                report("expired")
            }
        }
    }

    func check() {
        guard probe == nil, !clearing else { return }
        let web = view()
        probe = web
        web.load(URLRequest(url: statusPage, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 25))
        DispatchQueue.main.asyncAfter(deadline: .now() + 35) { [weak web] in
            if let web = web, web === self.probe { self.finish("unknown") }
        }
    }

    func finish(_ state: String) {
        probe?.stopLoading()
        probe = nil
        if clearing { return }
        let before = verified
        refresh?.invalidate()
        if state != "unknown" { verified = state == "verified" }
        if verified || state == "unknown" {
            refresh = Timer.scheduledTimer(withTimeInterval: state == "unknown" ? 120 : interval,
                                           repeats: false) { [weak self] _ in
                DispatchQueue.main.async { self?.check() }
            }
        }
        report(state)
        if verified && !before { showLibrary() }
        if before && !verified { page?.load(URLRequest(url: home)) }
    }

    // The signed-out status page also returns HTTP 200. Require a positive
    // account control or signed-in message. Never inspect form field values.
    func inspect(_ web: WKWebView, tries: Int = 0) {
        guard web === probe, let url = web.url, url.host == statusPage.host else { return }
        if url.path.hasSuffix("/login") { finish("expired"); return }
        guard url.path.hasSuffix("/status") else { finish("unknown"); return }
        web.evaluateJavaScript("""
            (() => {
              const text = document.body.innerText
              if (/you are logged out|你已退出登录|您已登出|你已登出/i.test(text) || document.querySelector('input#username')) return 'expired'
              if (/you are (?:currently )?logged in/i.test(text) ||
                  document.querySelector('a[href*="/logout"],button[data-testid="logout-button"]') ||
                  [...document.querySelectorAll('button,a')].some(e => /^(log out|sign out|退出登录)$/i.test(e.innerText.trim())))
                return 'verified'
              return 'unknown'
            })()
            """) { [weak web] result, _ in
            guard let web = web, web === self.probe else { return }
            let state = result as? String ?? "unknown"
            if state == "unknown" && tries < 30 {
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { self.inspect(web, tries: tries + 1) }
            } else { self.finish(state) }
        }
    }

    func webView(_ web: WKWebView, didFinish navigation: WKNavigation!) {
        guard let url = web.url else { return }
        if web === probe { inspect(web); return }
        guard web === page else { return }
        if url.host == home.host && url.path.hasSuffix("/login") {
            web.evaluateJavaScript("!!document.querySelector('input#username,input[type=email]')") { result, _ in
                if web === self.page && !self.verified { self.report(result as? Bool == true ? "form" : "waiting") }
            }
        } else if url.host == home.host && url.path.hasSuffix("/status") {
            check()
        } else if url.host == library.host && url.path.hasPrefix("/collection") {
            report("library")
        }
    }

    func failed(_ web: WKWebView, _ error: Error) {
        guard !clearing, (error as NSError).code != NSURLErrorCancelled else { return }
        if web === probe { finish("unknown") }
        else if web === page {
            report("error")
            let alert = NSAlert()
            alert.messageText = "暂时无法加载 Spotify"
            alert.informativeText = "请检查网络后重试，或返回 Music 使用官方 OAuth。"
            alert.addButton(withTitle: "重试")
            alert.addButton(withTitle: "关闭")
            if let win = window {
                alert.beginSheetModal(for: win) { response in
                    if response == .alertFirstButtonReturn { web.load(URLRequest(url: home)) }
                    else { win.close() }
                }
            }
        }
    }
    func webView(_ web: WKWebView, didFail navigation: WKNavigation!, withError error: Error) { failed(web, error) }
    func webView(_ web: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) { failed(web, error) }

    func webView(_ web: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        if action.targetFrame?.isMainFrame == false && action.request.url?.absoluteString == "about:blank" {
            decisionHandler(.allow); return
        }
        guard let url = action.request.url, let host = url.host, url.user == nil else {
            decisionHandler(.cancel); return
        }
        #if WEB_TEST
        let allowed = host == home.host && url.port == home.port && url.scheme == "http"
        #else
        let trusted = ["spotify.com", "accounts.google.com", "appleid.apple.com", "account.apple.com", "facebook.com"]
        let top = action.targetFrame?.isMainFrame ?? true
        let allowed = url.scheme == "https" && (url.port == nil || url.port == 443) &&
            (!top || trusted.contains { host == $0 || host.hasSuffix("." + $0) }) &&
            (web !== probe || host == statusPage.host || !top)
        #endif
        guard allowed else { decisionHandler(.cancel); return }
        if action.targetFrame == nil {
            decisionHandler(.cancel)
            if web === page { web.load(action.request) }
        } else { decisionHandler(.allow) }
    }
}

guard let profile = UUID(uuidString: CommandLine.arguments.dropFirst().first ?? "") else { exit(2) }
MainActor.assumeIsolated {
    let app = NSApplication.shared
    let delegate = SpotifyWeb(profile)
    app.delegate = delegate
    withExtendedLifetime(delegate) { app.run() }
}
