import Carbon.HIToolbox
import Cocoa
import Quartz
import UniformTypeIdentifiers
import WebKit

final class AppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate, NSMenuItemValidation,
    WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler {

    private(set) var window: NSWindow!
    private(set) var webView: StromWebView!
    #if STROM_EXPERIMENTAL
    private var pilot: Pilot?      // experimental: hands in front of the camera, off until started in the tree
    #endif
    private var sharingPicker: NSSharingServicePicker?
    private var titleObservation: NSKeyValueObservation?

    private var server: Process?
    private var serverInput: Pipe?
    private var serverURL: URL?
    private var outputBuffer = Data()
    private(set) var pageReady = false
    /// Commands that arrived before the page was ready (open-path, reveal-path, search…).
    private var pendingCommands: [(id: String, arg: String?)] = []
    // v0.7 (§16.5): Dock menu items pushed by the page, global shortcut state
    var dockPins: [(name: String, path: String)] = []
    var dockRecent: [String] = []
    var hotKeyRefs: [EventHotKeyRef] = []
    var hotKeyHandler: EventHandlerRef?
    var currentHotkey = "off"
    private var terminating = false
    // v0.8 (§17.2): native Quick Look panel driven by the page
    let quickLook = QuickLookController()
    // v1.0 (§19.11): Continuity Camera import; (§19.8) Dock badge = open proposals
    let continuity = ContinuityImporter()
    // §22: native window chrome of the Mac look (Liquid Glass sidebar, title-bar toolbar, SF Symbols); Classic removes it
    let chrome = NativeChrome()
    var badgeCount = -1   // -1: no count from the page yet

    private var appVersion: String {
        (Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String) ?? "0"
    }
    private var logPath: String {
        (NSHomeDirectory() as NSString).appendingPathComponent("Library/Logs/Strom/strom.log")
    }

    // MARK: - Lifecycle

    func applicationDidFinishLaunching(_ notification: Notification) {
        #if STROM_SPARKLE
        Updates.shared.start()   // before the menu: Check for Updates… targets it
        #endif
        NSApp.mainMenu = MainMenu.build(target: self)
        NSApp.servicesProvider = self      // Finder › Services › Open in Strom (§16.2)
        NSUpdateDynamicServices()
        createWindow()
        startServer()
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        showWindow()
        return true
    }

    func applicationWillTerminate(_ notification: Notification) {
        terminating = true
        #if STROM_EXPERIMENTAL
        pilot?.stop()
        #endif
        setGlobalHotkey("off")
        stopServer()
    }

    // Folders dropped on the Dock icon, "Open With › Strom", `open -a Strom dir`
    // and `strom <path>` when Strom wasn't running.
    // strom:// links arrive here too (§16.1).
    func application(_ application: NSApplication, open urls: [URL]) {
        for url in urls {
            if url.isFileURL {
                enqueue("open-path", arg: url.path)
            } else if url.scheme?.lowercased() == "strom" {
                handleStromURL(url)
            }
        }
    }

    /// Runs a page command now, or as soon as the page is ready, and shows the window.
    func enqueue(_ id: String, arg: String? = nil) {
        if pageReady {
            runCommand(id, arg: arg)
            showWindow()
        } else if pendingCommands.count < 50 {
            pendingCommands.append((id: id, arg: arg))
        }
    }

    // MARK: - Window

    /// Settings › General › Appearance: System (follow the Mac, the default), Light or Dark. Stored by the engine as
    /// `appearance` in the cz.strom.app defaults domain, read here at launch so the window opens in the right look;
    /// the page sends every change (native.js → "appearance"), so it applies live. The older hidden key
    /// `Appearance` (1.1.4: `defaults write cz.strom.app Appearance dark`) is moved to `appearance` once.
    /// The window, its menus, Quick Look and the page (prefers-color-scheme) all follow NSApp.appearance; with
    /// System it is nil and macOS switches Light/Dark live.
    private func applyAppearance(_ value: String? = nil) {
        let d = UserDefaults.standard
        if value == nil, d.string(forKey: "appearance") == nil, let old = d.string(forKey: "Appearance")?.lowercased(),
           ["light", "dark", "system"].contains(old) {
            d.set(old, forKey: "appearance")      // the hidden key of 1.1.4 becomes the setting Settings shows
            d.removeObject(forKey: "Appearance")
        }
        let v = (value ?? d.string(forKey: "appearance") ?? "system").lowercased()
        switch v {
        case "light": NSApp.appearance = NSAppearance(named: .aqua)
        case "dark": NSApp.appearance = NSAppearance(named: .darkAqua)
        default: NSApp.appearance = nil
        }
    }

    private func createWindow() {
        applyAppearance()
        let config = WKWebViewConfiguration()
        config.userContentController.add(self, name: "strom")
        config.userContentController.addUserScript(chrome.userScript())
        config.applicationNameForUserAgent = "StromNative/\(appVersion)"
        config.preferences.javaScriptCanOpenWindowsAutomatically = false

        webView = StromWebView(frame: NSRect(x: 0, y: 0, width: 1280, height: 820), configuration: config)
        webView.navigationDelegate = self
        webView.uiDelegate = self
        webView.allowsBackForwardNavigationGestures = false
        webView.allowsMagnification = false
        if #available(macOS 13.3, *) {
            // Safari › Develop menu, opt-in: defaults write cz.strom.app WebInspector -bool YES
            webView.isInspectable = UserDefaults.standard.bool(forKey: "WebInspector")
        }

        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1280, height: 820),
                          styleMask: [.titled, .closable, .miniaturizable, .resizable],
                          backing: .buffered, defer: false)
        window.title = "Strom"
        window.minSize = NSSize(width: 720, height: 460)
        window.isReleasedWhenClosed = false
        window.tabbingMode = .disallowed
        chrome.install(in: window, webView: webView)      // Mac look: full-size content, glass behind the sidebar (§22)
        window.delegate = self
        if !window.setFrameUsingName("StromMainWindow") { window.center() }
        window.setFrameAutosaveName("StromMainWindow")

        titleObservation = webView.observe(\.title, options: [.new]) { [weak self] view, _ in
            let title = view.title ?? ""
            self?.window.title = title.isEmpty ? "Strom" : title
        }
        window.makeKeyAndOrderFront(nil)

        // Quick Look (§17.2): arrows in the panel move the selection in the page
        webView.quickLook = quickLook
        quickLook.onMove = { [weak self] delta in
            guard let self = self, self.pageReady else { return }
            self.webView.evaluateJavaScript("window.stromNative && window.stromNative.qlMove ? window.stromNative.qlMove(\(delta < 0 ? -1 : 1)) : false",
                                            completionHandler: nil)
        }
        quickLook.onClose = { [weak self] in
            guard let self = self, !self.terminating, self.window.isVisible else { return }
            self.window.makeKeyAndOrderFront(nil)
        }

        // Continuity Camera (§19.11): the web view is the requestor in the responder chain
        webView.continuity = continuity
        setUpContinuity()
    }

    func showWindow() {
        guard window != nil else { return }   // an intent may arrive before launch finished
        if window.isMiniaturized { window.deminiaturize(nil) }
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    // MARK: - Server process

    private func startServer() {
        guard let exe = Bundle.main.url(forAuxiliaryExecutable: "strom-server") else {
            fail("The Strom server (strom-server) is missing from the app bundle.")
            return
        }
        let process = Process()
        process.executableURL = exe
        var args = ["--shell"]
        // a folder/file the app was opened with becomes the start folder
        if let i = pendingCommands.firstIndex(where: { $0.id == "open-path" && $0.arg != nil }),
           let first = pendingCommands[i].arg {
            args += ["--start", first]
            pendingCommands.remove(at: i)
        }
        process.arguments = args

        let output = Pipe()
        let input = Pipe()  // our end stays open; the server exits when it closes
        process.standardOutput = output
        process.standardInput = input
        process.standardError = FileHandle.nullDevice  // the server logs to ~/Library/Logs/Strom

        output.fileHandleForReading.readabilityHandler = { [weak self] handle in
            let data = handle.availableData
            if data.isEmpty {
                handle.readabilityHandler = nil
                return
            }
            DispatchQueue.main.async { self?.consume(data) }
        }
        process.terminationHandler = { [weak self] proc in
            let status = proc.terminationStatus
            DispatchQueue.main.async { self?.serverExited(status: status) }
        }

        do {
            try process.run()
        } catch {
            fail("Strom couldn't start its server: \(error.localizedDescription)")
            return
        }
        server = process
        serverInput = input
        DispatchQueue.main.asyncAfter(deadline: .now() + 20) { [weak self] in
            guard let self = self, self.serverURL == nil, !self.terminating else { return }
            self.fail("The Strom server didn't start within 20 seconds.")
        }
    }

    private func consume(_ data: Data) {
        outputBuffer.append(data)
        while let newline = outputBuffer.firstIndex(of: 0x0A) {
            let lineData = outputBuffer.subdata(in: outputBuffer.startIndex..<newline)
            outputBuffer.removeSubrange(outputBuffer.startIndex...newline)
            guard let line = String(data: lineData, encoding: .utf8)?
                .trimmingCharacters(in: .whitespacesAndNewlines) else { continue }
            if line.hasPrefix("STROM_URL="), serverURL == nil,
               let url = URL(string: String(line.dropFirst("STROM_URL=".count))) {
                serverURL = url
                webView.load(URLRequest(url: url))
                fetchToken(base: url, attempt: 1)
            } else if line == "STROM_SHOW" {
                showWindow()
            }
        }
    }

    private func serverExited(status: Int32) {
        if terminating { return }
        if serverURL == nil {
            fail("The Strom server stopped unexpectedly (exit code \(status)).")
        } else {
            // "Quit Strom" inside the window stops the server: quit the app too.
            NSApp.terminate(nil)
        }
    }

    /// Reads the API token from the strom-token meta tag of the server's page
    /// (the same way the web UI gets it) for the Shortcuts actions (§17.1).
    private func fetchToken(base: URL, attempt: Int) {
        var request = URLRequest(url: base)
        request.timeoutInterval = 5
        request.cachePolicy = .reloadIgnoringLocalCacheData
        URLSession.shared.dataTask(with: request) { [weak self] data, _, _ in
            let token = data.flatMap { String(data: $0, encoding: .utf8) }.flatMap { StromServerInfo.metaToken($0) }
            DispatchQueue.main.async {
                guard let self = self, !self.terminating else { return }
                if let token = token {
                    StromServerInfo.shared.set(base: base, token: token)
                    AppleModelBridge.shared.start()   // §19.8/§19.14: no-op without FoundationModels
                    NativeExtractBridge.shared.start()   // §20.6: PDFKit text for the chat index
                } else if attempt < 5 {
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { [weak self] in
                        self?.fetchToken(base: base, attempt: attempt + 1)
                    }
                } else {
                    NSLog("Strom: couldn't read the API token; Shortcuts actions won't work")
                }
            }
        }.resume()
    }

    private func stopServer() {
        StromServerInfo.shared.set(base: nil, token: nil)
        try? serverInput?.fileHandleForWriting.close()
        guard let process = server, process.isRunning else { return }
        process.terminate()  // SIGTERM: the server removes instance.json and exits
        let deadline = Date().addingTimeInterval(1.5)
        while process.isRunning && Date() < deadline { usleep(20_000) }
        if process.isRunning { kill(process.processIdentifier, SIGKILL) }
    }

    private func fail(_ message: String) {
        guard !terminating else { return }
        terminating = true
        stopServer()
        let alert = NSAlert()
        alert.alertStyle = .critical
        alert.messageText = "Strom can't open"
        alert.informativeText = message + "\n\nDetails are in the log:\n" + logPath
        alert.addButton(withTitle: "Quit")
        alert.addButton(withTitle: "Show Log")
        if alert.runModal() == .alertSecondButtonReturn {
            let target = FileManager.default.fileExists(atPath: logPath) ? logPath : (logPath as NSString).deletingLastPathComponent
            NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: target)])
        }
        NSApp.terminate(nil)
    }

    // MARK: - Menu → web UI

    /// Runs a command in the web UI (window.stromNative.run). Edit commands
    /// fall back to the standard AppKit action when focus is in a text field.
    func runCommand(_ id: String, arg: String? = nil, nativeFallback: Selector? = nil, viaKey: Bool = false) {
        guard pageReady else { return }
        let script = "window.stromNative ? window.stromNative.run(\(js(id)), \(js(arg)), \(viaKey)) : 'not-ready'"
        webView.evaluateJavaScript(script) { [weak self] result, _ in
            guard let self = self else { return }
            switch (result as? String) ?? "" {
            case "native":
                if let sel = nativeFallback { NSApp.sendAction(sel, to: nil, from: self) }
            case "disabled" where id == "close-tab":
                self.window.performClose(nil)
            default:
                break
            }
        }
    }

    @objc func menuCommand(_ sender: NSMenuItem) {
        guard let info = sender.representedObject as? MenuCommand else { return }
        let viaKey = NSApp.currentEvent?.type == .keyDown
        // A held ⌘⌫ repeats its key equivalent; each repeat would trash the row selected after the
        // previous one. Move to Trash acts once per press, like the page's own Delete key.
        // (isARepeat is only valid for key events, hence the viaKey check first.)
        if info.id == "trash", viaKey, NSApp.currentEvent?.isARepeat == true { return }
        runCommand(info.id, arg: info.arg, nativeFallback: info.nativeFallback, viaKey: viaKey)
    }

    @objc func showAbout(_ sender: Any?) {
        if pageReady { runCommand("about") } else { NSApp.orderFrontStandardAboutPanel(nil) }
    }

    func validateMenuItem(_ menuItem: NSMenuItem) -> Bool {
        if menuItem.action == #selector(menuCommand(_:)) { return pageReady }
        return true
    }

    // MARK: - WKScriptMessageHandler

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
        guard let body = message.body as? [String: Any], let cmd = body["cmd"] as? String else { return }
        switch cmd {
        case "ready":
            pageReady = true
            let queued = pendingCommands
            pendingCommands.removeAll()
            for c in queued { runCommand(c.id, arg: c.arg) }
        case "close-window":
            window.performClose(nil)
        #if STROM_EXPERIMENTAL
        case "pilot-start":
            if pilot == nil { pilot = Pilot(webView: webView) }
            pilot?.start()
        case "pilot-stop":
            pilot?.stop()
        case "open-privacy":
            Pilot.openPrivacy()
        #endif
        case "drag-out":
            webView.pendingDragPaths = stringList(body["paths"])
        case "pasteboard-write":
            pasteboardWrite(paths: stringList(body["paths"]), rid: body["rid"] as? String)
        case "pasteboard-read":
            pasteboardRead(rid: body["rid"] as? String)
        case "open-with-list":
            openWithList(path: body["path"] as? String ?? "", rid: body["rid"] as? String)
        case "open-with":
            openWith(paths: stringList(body["paths"]), app: body["app"] as? String ?? "", rid: body["rid"] as? String)
        case "open-with-other":
            openWithOther(paths: stringList(body["paths"]), rid: body["rid"] as? String)
        case "share":
            share(paths: stringList(body["paths"]), x: number(body["x"]), y: number(body["y"]), rid: body["rid"] as? String)
        case "dock-items":
            let pins = (body["pins"] as? [Any]) ?? []
            dockPins = pins.compactMap { item -> (name: String, path: String)? in
                guard let d = item as? [String: Any], let p = d["path"] as? String, p.hasPrefix("/") else { return nil }
                let n = (d["name"] as? String) ?? ""
                return (name: n.isEmpty ? (p as NSString).lastPathComponent : n, path: p)
            }
            if dockPins.count > 15 { dockPins = Array(dockPins.prefix(15)) }
            dockRecent = Array(stringList(body["recent"]).prefix(10))
        case "hotkey":
            setGlobalHotkey(body["value"] as? String ?? "off")
        case "appearance":
            applyAppearance(body["value"] as? String ?? "system")
            chrome.sendState()
        case "look":
            chrome.setLook(body["value"] as? String ?? "mac")      // Settings › General › Look, live (§22)
        case "chrome":
            chrome.apply(body)
        case "symbols":
            let symbols = (body["symbols"] as? [String: String]) ?? [:]
            let files = (body["files"] as? [String: String]) ?? [:]
            reply(body["rid"] as? String, NativeChrome.icons(symbols: symbols, files: files))
        case "quicklook":
            // §17.2: toggle the Quick Look panel (refresh: update an open panel only)
            let index = (body["index"] as? NSNumber)?.intValue ?? 0
            quickLook.handle(paths: stringList(body["paths"]), index: index,
                             refresh: (body["refresh"] as? Bool) ?? false)
        // v1.0 (§19.17)
        case "import-iphone":
            importFromiPhone(folder: body["folder"] as? String, x: body["x"], y: body["y"], rid: body["rid"] as? String)
        case "badge":
            setBadge((body["count"] as? NSNumber)?.intValue ?? 0)
        case "notify":
            StromNotifier.shared.post(kind: body["kind"] as? String ?? "info",
                                      title: body["title"] as? String ?? "",
                                      body: body["body"] as? String ?? "",
                                      force: (body["force"] as? Bool) ?? false)
        default:
            break
        }
    }

    // MARK: - Bridge commands (DESIGN §15.5)

    /// Answers a stromNative.call(): window.stromNative._reply(rid, <JSON>).
    func reply(_ rid: String?, _ payload: [String: Any]) {
        guard let rid = rid, !rid.isEmpty else { return }
        guard JSONSerialization.isValidJSONObject(payload),
              let data = try? JSONSerialization.data(withJSONObject: payload),
              let json = String(data: data, encoding: .utf8) else { return }
        webView.evaluateJavaScript("window.stromNative && window.stromNative._reply(\(js(rid)), \(json))",
                                   completionHandler: nil)
    }

    private func stringList(_ value: Any?) -> [String] {
        ((value as? [Any]) ?? []).compactMap { $0 as? String }.filter { $0.hasPrefix("/") }
    }

    func number(_ value: Any?) -> CGFloat {
        if let n = value as? NSNumber { return CGFloat(n.doubleValue) }
        return 0
    }

    private func fileURLs(_ paths: [String]) -> [URL] {
        paths.map { URL(fileURLWithPath: $0) }
    }

    // Copy/Cut in Strom: the files' URLs go to the general pasteboard (Finder, Mail… can paste).
    private func pasteboardWrite(paths: [String], rid: String?) {
        let pasteboard = NSPasteboard.general
        let urls = paths.filter { FileManager.default.fileExists(atPath: $0) }.map { NSURL(fileURLWithPath: $0) }
        if !urls.isEmpty {
            _ = pasteboard.clearContents()
            _ = pasteboard.writeObjects(urls)
        }
        reply(rid, ["changeCount": pasteboard.changeCount, "ok": !urls.isEmpty])
    }

    // Paste in Strom: which files (if any) are on the pasteboard, and its changeCount.
    private func pasteboardRead(rid: String?) {
        let pasteboard = NSPasteboard.general
        let options: [NSPasteboard.ReadingOptionKey: Any] = [.urlReadingFileURLsOnly: true]
        let urls = pasteboard.readObjects(forClasses: [NSURL.self], options: options) as? [URL] ?? []
        let paths = urls.filter { $0.isFileURL }.map { $0.path }
        reply(rid, ["changeCount": pasteboard.changeCount, "paths": paths])
    }

    // "Open With ›": apps that can open the item, default first, with 32 px icons.
    private func openWithList(path: String, rid: String?) {
        guard path.hasPrefix("/") else { reply(rid, ["apps": [Any]()]); return }
        let url = URL(fileURLWithPath: path)
        let workspace = NSWorkspace.shared
        let defaultApp = workspace.urlForApplication(toOpen: url)?.standardizedFileURL
        var candidates = workspace.urlsForApplications(toOpen: url)
        if let def = defaultApp { candidates.insert(def, at: 0) }

        var seen = Set<String>()
        var apps: [(name: String, path: String, isDefault: Bool)] = []
        for appURL in candidates {
            let appPath = appURL.standardizedFileURL.path
            if seen.contains(appPath) { continue }
            seen.insert(appPath)
            var name = FileManager.default.displayName(atPath: appPath)
            if name.lowercased().hasSuffix(".app") { name = String(name.dropLast(4)) }
            apps.append((name: name, path: appPath, isDefault: appPath == defaultApp?.path))
        }
        apps.sort { a, b in
            if a.isDefault != b.isDefault { return a.isDefault }
            return a.name.localizedStandardCompare(b.name) == .orderedAscending
        }
        let list: [[String: Any]] = apps.prefix(20).map { app in
            var entry: [String: Any] = ["name": app.name, "path": app.path, "isDefault": app.isDefault]
            if let icon = pngDataURL(workspace.icon(forFile: app.path), pixels: 32) { entry["icon"] = icon }
            return entry
        }
        reply(rid, ["apps": list])
    }

    private func openWith(paths: [String], app: String, rid: String?) {
        guard !paths.isEmpty, app.hasPrefix("/"), FileManager.default.fileExists(atPath: app) else {
            reply(rid, ["ok": false, "error": "The application can’t be found."])
            return
        }
        launch(paths: paths, appURL: URL(fileURLWithPath: app), rid: rid)
    }

    private func launch(paths: [String], appURL: URL, rid: String?) {
        let configuration = NSWorkspace.OpenConfiguration()
        configuration.activates = true
        NSWorkspace.shared.open(fileURLs(paths), withApplicationAt: appURL, configuration: configuration) { [weak self] _, error in
            DispatchQueue.main.async {
                if let error = error {
                    self?.reply(rid, ["ok": false, "error": error.localizedDescription])
                } else {
                    self?.reply(rid, ["ok": true])
                }
            }
        }
    }

    // "Open With › Other…": choose any app in /Applications.
    private func openWithOther(paths: [String], rid: String?) {
        guard !paths.isEmpty else { reply(rid, ["ok": false]); return }
        let panel = NSOpenPanel()
        panel.directoryURL = URL(fileURLWithPath: "/Applications", isDirectory: true)
        panel.allowedContentTypes = [.applicationBundle]
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowsMultipleSelection = false
        panel.treatsFilePackagesAsDirectories = false
        panel.prompt = "Open"
        panel.message = paths.count == 1
            ? "Choose an application to open “\((paths[0] as NSString).lastPathComponent)”."
            : "Choose an application to open \(paths.count) items."
        panel.beginSheetModal(for: window) { [weak self] response in
            guard let self = self else { return }
            if response == .OK, let appURL = panel.url {
                self.launch(paths: paths, appURL: appURL, rid: rid)
            } else {
                self.reply(rid, ["ok": false, "cancelled": true])
            }
        }
    }

    // "Share…": the system share menu (AirDrop, Mail, Messages, Notes…) at the click position.
    private func share(paths: [String], x: CGFloat, y: CGFloat, rid: String?) {
        let urls = fileURLs(paths.filter { FileManager.default.fileExists(atPath: $0) })
        guard !urls.isEmpty else { reply(rid, ["ok": false, "error": "Nothing to share."]); return }
        let zoom = webView.pageZoom > 0 ? webView.pageZoom : 1
        let px = x * zoom
        let py = webView.isFlipped ? y * zoom : webView.bounds.height - y * zoom
        let picker = NSSharingServicePicker(items: urls)
        sharingPicker = picker
        reply(rid, ["ok": true])  // answer first: show(relativeTo:) may run the menu modally
        picker.show(relativeTo: NSRect(x: px, y: py, width: 1, height: 1), of: webView, preferredEdge: .minY)
    }

    /// NSImage → "data:image/png;base64,…" of pixels × pixels.
    private func pngDataURL(_ image: NSImage, pixels: Int) -> String? {
        guard let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels,
                                         bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                         colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0) else { return nil }
        rep.size = NSSize(width: pixels, height: pixels)
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
        image.draw(in: NSRect(x: 0, y: 0, width: pixels, height: pixels), from: .zero, operation: .sourceOver, fraction: 1)
        NSGraphicsContext.restoreGraphicsState()
        guard let png = rep.representation(using: .png, properties: [:]) else { return nil }
        return "data:image/png;base64," + png.base64EncodedString()
    }

    // MARK: - WKNavigationDelegate / WKUIDelegate

    func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let url = navigationAction.request.url else { decisionHandler(.cancel); return }
        if let base = serverURL, url.scheme == base.scheme, url.host == base.host, url.port == base.port {
            decisionHandler(.allow)
            return
        }
        if ["about", "blob", "data"].contains(url.scheme ?? "") {
            decisionHandler(.allow)
            return
        }
        // Web links, mail links and System Settings links open outside Strom. Nothing else does:
        // the page cannot make the Mac open a file, another app's link or a script through this door.
        openOutside(url)
        decisionHandler(.cancel)
    }

    /// The only kinds of address the window hands to the Mac. Everything else is dropped.
    private static let outsideSchemes: Set<String> = ["https", "http", "mailto", "x-apple.systempreferences"]

    private func openOutside(_ url: URL) {
        guard let scheme = url.scheme?.lowercased(), AppDelegate.outsideSchemes.contains(scheme) else {
            NSLog("Strom: did not open %@ (only web, mail and System Settings links leave the window)", url.scheme ?? "?")
            return
        }
        NSWorkspace.shared.open(url)
    }

    func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) {
        pageReady = false  // new document: wait for native.js to say "ready" again
        quickLook.close()
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        window.makeFirstResponder(webView)  // keyboard shortcuts work without a click first
    }

    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                 for navigationAction: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let url = navigationAction.request.url { openOutside(url) }
        return nil
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        if let url = serverURL { webView.load(URLRequest(url: url)) }
    }

    func webView(_ webView: WKWebView, runJavaScriptAlertPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
        let alert = NSAlert()
        alert.messageText = message
        alert.addButton(withTitle: "OK")
        alert.beginSheetModal(for: window) { _ in completionHandler() }
    }

    func webView(_ webView: WKWebView, runJavaScriptConfirmPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        let alert = NSAlert()
        alert.messageText = message
        alert.addButton(withTitle: "OK")
        alert.addButton(withTitle: "Cancel")
        alert.beginSheetModal(for: window) { response in completionHandler(response == .alertFirstButtonReturn) }
    }

    // MARK: - Page queries for the Shortcuts actions (§17.1)

    /// Answers stromNative.query(kind) ("selection" | "current") as a JSON string; nil if unavailable.
    func queryPage(_ kind: String, completion: @escaping (String?) -> Void) {
        guard pageReady, kind == "selection" || kind == "current" else { completion(nil); return }
        let script = "window.stromNative && window.stromNative.query ? window.stromNative.query(\(js(kind))) : null"
        webView.evaluateJavaScript(script) { result, _ in
            completion(result as? String)
        }
    }

    // MARK: - Quick Look panel control (§17.2; fallback when the web view isn't first responder)

    // These come from an Objective-C category on NSObject, so they aren't main-actor
    // isolated; AppKit always calls them on the main thread.
    override func acceptsPreviewPanelControl(_ panel: QLPreviewPanel!) -> Bool {
        MainActor.assumeIsolated { quickLook.accepts(panel) }
    }

    override func beginPreviewPanelControl(_ panel: QLPreviewPanel!) {
        MainActor.assumeIsolated { quickLook.begin(panel) }
    }

    override func endPreviewPanelControl(_ panel: QLPreviewPanel!) {
        MainActor.assumeIsolated { quickLook.end(panel) }
    }

    // MARK: - Helpers

    func js(_ value: String?) -> String {
        guard let value = value,
              let data = try? JSONSerialization.data(withJSONObject: value, options: .fragmentsAllowed),
              let text = String(data: data, encoding: .utf8) else { return "null" }
        return text
    }
}

/// Base URL + API token of the bundled server, readable from any thread
/// (the Shortcuts actions run outside the main thread, §17.1).
final class StromServerInfo: @unchecked Sendable {
    static let shared = StromServerInfo()

    struct Info {
        let base: URL
        let token: String
    }

    private let lock = NSLock()
    private var info: Info?

    func set(base: URL?, token: String?) {
        lock.lock()
        defer { lock.unlock() }
        if let base = base, let token = token, !token.isEmpty {
            info = Info(base: base, token: token)
        } else {
            info = nil
        }
    }

    var current: Info? {
        lock.lock()
        defer { lock.unlock() }
        return info
    }

    /// content of <meta name="strom-token" content="…"> (hex), or nil.
    static func metaToken(_ html: String) -> String? {
        guard let nameRange = html.range(of: "name=\"strom-token\"") else { return nil }
        let rest = html[nameRange.upperBound...]
        guard let contentRange = rest.range(of: "content=\"") else { return nil }
        let value = rest[contentRange.upperBound...].prefix { $0 != "\"" }
        let token = String(value)
        guard !token.isEmpty, token.count <= 256,
              token.unicodeScalars.allSatisfy({ CharacterSet.alphanumerics.contains($0) }) else { return nil }
        return token
    }

    /// Waits until the server is known (polls every 100 ms), nil after `timeout` seconds.
    func wait(timeout: TimeInterval) async -> Info? {
        let deadline = Date().addingTimeInterval(timeout)
        while true {
            if let info = current { return info }
            if Date() >= deadline { return nil }
            try? await Task.sleep(nanoseconds: 100_000_000)
        }
    }
}
