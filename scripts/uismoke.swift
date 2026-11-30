// uismoke: opens Strom's window page in the Mac's own web engine (WebKit) and lets the app test itself.
// Compiled and run by scripts/smoke_build.py on a Mac; needs only Xcode's command-line tools.
//
//   uismoke <url of the test engine> <path of uismoke-driver.js>
//
// The engine it talks to was started by smoke_build.py with --test on a private temporary home, so nothing here
// can touch your files or your Strom data. The page gets a private, empty store that is thrown away at the end.
// Prints the report; exit status 0 = all passed, 1 = a check failed, 2 = no result in time, 3 = the page did not load.
import Cocoa
import WebKit

final class Runner: NSObject, NSApplicationDelegate, WKNavigationDelegate {
    let url: URL
    let driver: String
    var window: NSWindow!
    var web: WKWebView!
    var ticks = 0
    var finished = false

    init(url: URL, driver: String) {
        self.url = url
        self.driver = driver
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.appearance = NSAppearance(named: .aqua)      // a light Mac, so the white look is checked whatever this Mac is set to
        let config = WKWebViewConfiguration()
        config.websiteDataStore = WKWebsiteDataStore.nonPersistent()
        let frame = NSRect(x: 0, y: 0, width: 1280, height: 820)
        web = WKWebView(frame: frame, configuration: config)
        web.navigationDelegate = self
        window = NSWindow(contentRect: frame, styleMask: [.titled, .closable, .resizable], backing: .buffered, defer: false)
        window.title = "Strom (smoke test)"
        window.contentView = web
        window.center()
        window.orderFrontRegardless()      // a window that is not on screen is not drawn, and the tree must draw
        web.load(URLRequest(url: url))
        Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self] _ in self?.poll() }
    }

    func poll() {
        if finished { return }
        ticks += 1
        if ticks > 300 { finish(2, "FAIL  window: no result within 150 seconds"); return }
        web.evaluateJavaScript(driver) { [weak self] result, _ in
            guard let self = self, !self.finished, let text = result as? String, !text.isEmpty else { return }
            guard let data = text.data(using: .utf8),
                  let obj = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] else {
                self.finish(1, "FAIL  window: the page sent a report that cannot be read")
                return
            }
            let failed = (obj["failed"] as? NSNumber)?.intValue ?? 1
            let passed = (obj["passed"] as? NSNumber)?.intValue ?? 0
            let report = (obj["text"] as? String) ?? ""
            self.finish((failed == 0 && passed > 0) ? 0 : 1, report + "\n\(passed) of \(passed + failed) window checks passed")
        }
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        // the test window goes nowhere but to the test engine on this computer
        let u = navigationAction.request.url
        let own = u?.host == url.host && u?.port == url.port && u?.scheme == url.scheme
        let inner = ["about", "blob", "data"].contains(u?.scheme ?? "")
        decisionHandler(own || inner ? .allow : .cancel)
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        finish(3, "FAIL  window: the page did not load: \(error.localizedDescription)")
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        finish(3, "FAIL  window: the page did not load: \(error.localizedDescription)")
    }

    func finish(_ code: Int32, _ text: String) {
        if finished { return }
        finished = true
        print(text)
        fflush(stdout)
        exit(code)
    }
}

let args = CommandLine.arguments
guard args.count == 3, let url = URL(string: args[1]), let driver = try? String(contentsOfFile: args[2], encoding: .utf8) else {
    print("usage: uismoke <url> <uismoke-driver.js>")
    exit(64)
}
let app = NSApplication.shared
let runner = Runner(url: url, driver: driver)
app.delegate = runner
app.setActivationPolicy(.accessory)      // no Dock icon, no menu bar: it is a test, not the app
app.run()
