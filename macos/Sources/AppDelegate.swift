import Carbon.HIToolbox
import Cocoa
import Quartz
import Security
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
    /// The engine's origin, http://127.0.0.1:<port>/ (no query): navigation and bridge checks, StromServerInfo.
    private var serverURL: URL?
    /// What the window loaded: the origin with a launch key (?k=…), valid for the engine's whole run (reloads).
    private var launchURL: URL?
    private var outputBuffer = Data()
    /// Counts engine starts; output, exits and timers of an engine that was replaced are ignored.
    private var engineGeneration = 0
    // AD-1: our own credentials for the engine, new for every engine start, sent on its stdin only.
    private var shellToken = ""
    private var launchKey = ""
    private var handshakeAcked = false        // the engine printed STROM_HANDSHAKE=ok
    private var activatedElsewhere = false    // AD-2: a Strom that already runs opened our folder (STROM_ACTIVATED)
    private var restartedOnce = false         // AD-4: one automatic restart after an unexpected exit, then ask
    private var quitInProgress = false        // applicationShouldTerminate answered .terminateLater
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
    // WP N: what the page last reported for the menu bar (EditMenu.swift), read whenever a menu opens
    var pageMenuState = PageMenuState()

    private var appVersion: String {
        (Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String) ?? "0"
    }
    private var logPath: String {
        if let dir = AppDelegate.privateConfigDir {   // the engine keeps its log in the private configuration
            return (dir as NSString).appendingPathComponent("Logs/strom.log")
        }
        return (NSHomeDirectory() as NSString).appendingPathComponent("Library/Logs/Strom/strom.log")
    }

    /// $STROM_CONFIG: a private configuration (scripts/mac-check.sh). The engine keeps everything in that folder
    /// (it inherits our environment); the window keeps no web data and saves no frame, and the shell writes nothing
    /// to the defaults domain, so the owner's own Strom is not touched.
    static let privateConfigDir: String? = {
        let dir = ProcessInfo.processInfo.environment["STROM_CONFIG"] ?? ""
        return dir.isEmpty ? nil : dir
    }()

    // MARK: - Lifecycle

    func applicationDidFinishLaunching(_ notification: Notification) {
        #if STROM_SPARKLE
        // before the menu: Check for Updates… targets it (not on a private configuration: Sparkle keeps its
        // state in the defaults domain)
        if AppDelegate.privateConfigDir == nil { Updates.shared.start() }
        #endif
        StromNotifier.shared.installDelegate()   // before launch ends: a click on a notification arrives here
        NSApp.mainMenu = MainMenu.build(target: self)
        NSApp.servicesProvider = self      // Finder › Services › Open in Strom (§16.2)
        NSUpdateDynamicServices()
        createWindow()
        startServer()
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    // AD-8: restorable state is decoded securely (NSSecureCoding only)
    func applicationSupportsSecureRestorableState(_ app: NSApplication) -> Bool { true }

    /// AD-4: ⌘Q, the Dock, logout. Asks first when operations are still running, then stops the engine off the
    /// main thread and quits when it has exited (its ordered shutdown removes partly copied files).
    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        if quitInProgress { return .terminateCancel }   // the first request is still being answered
        quitInProgress = true
        guard !terminating, server?.isRunning == true, let info = StromServerInfo.shared.current else {
            stopEngineThenQuit()
            return .terminateLater
        }
        runningJobCount(info) { [weak self] count in
            guard let self = self else { return }
            if let count = count, count > 0, !self.confirmQuit(running: count) {
                self.quitInProgress = false
                NSApp.reply(toApplicationShouldTerminate: false)
                return
            }
            self.stopEngineThenQuit()   // nothing unfinished, or no answer from the engine: quit without asking
        }
        return .terminateLater
    }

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
        if value == nil, AppDelegate.privateConfigDir == nil, d.string(forKey: "appearance") == nil,
           let old = d.string(forKey: "Appearance")?.lowercased(),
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
        if AppDelegate.privateConfigDir != nil {
            // private configuration: no cookies, page storage or cache shared with the owner's Strom, none kept
            config.websiteDataStore = WKWebsiteDataStore.nonPersistent()
        }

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
        if AppDelegate.privateConfigDir != nil {
            window.center()                 // private configuration: the owner's saved frame is neither used nor changed
            window.isRestorable = false
        } else {
            if !window.setFrameUsingName("StromMainWindow") { window.center() }
            window.setFrameAutosaveName("StromMainWindow")
        }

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
        engineGeneration += 1
        let generation = engineGeneration
        // AD-1: a new shellToken and launch key for every engine start (64 hex digits each)
        shellToken = AppDelegate.randomHex(32) ?? ""
        launchKey = AppDelegate.randomHex(32) ?? ""
        handshakeAcked = false

        let process = Process()
        process.executableURL = exe
        process.qualityOfService = .utility   // AD-8: the engine works in the background of the window
        var args = ["--shell"]
        // The first folder or file the app was opened with: the engine starts in that folder (for a file, the
        // file's folder; --start takes only a folder) and hands it to a Strom that already runs on this data
        // folder (AD-2). The command stays queued: the page shows the start folder only when it has no saved
        // tabs, so its open-path (a new tab; for a file, its folder with the file selected, as when Strom
        // already runs) is what brings the folder or file into view.
        if let first = pendingCommands.first(where: { $0.id == "open-path" && $0.arg != nil })?.arg {
            var isDir: ObjCBool = false
            if FileManager.default.fileExists(atPath: first, isDirectory: &isDir) {
                args += ["--start", isDir.boolValue ? first : (first as NSString).deletingLastPathComponent]
            }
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
            DispatchQueue.main.async { self?.consume(data, generation: generation) }
        }
        process.terminationHandler = { [weak self] proc in
            let status = proc.terminationStatus
            let reason = proc.terminationReason
            DispatchQueue.main.async { self?.serverExited(status: status, reason: reason, generation: generation) }
        }

        do {
            try process.run()
        } catch {
            fail("Strom couldn't start its server: \(error.localizedDescription)")
            return
        }
        server = process
        serverInput = input
        // AD-1: the handshake is the first line on the engine's stdin (never in argv, the environment or a file).
        // A write to an engine that already died must not end the app with SIGPIPE.
        signal(SIGPIPE, SIG_IGN)
        if !shellToken.isEmpty, !launchKey.isEmpty {
            // AD-7: caps are the native services this shell offers (Power.swift)
            let line = "{\"v\":1,\"shellToken\":\"\(shellToken)\",\"launchKey\":\"\(launchKey)\",\"caps\":[\"\(PowerBridge.capability)\"]}\n"
            do {
                try input.fileHandleForWriting.write(contentsOf: Data(line.utf8))
            } catch {
                NSLog("Strom: couldn't send the handshake to the engine (%@)", error.localizedDescription)
            }
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 20) { [weak self] in
            guard let self = self, self.engineGeneration == generation, self.serverURL == nil, !self.terminating else { return }
            self.fail("The Strom server didn't start within 20 seconds.")
        }
    }

    private func consume(_ data: Data, generation: Int) {
        guard generation == engineGeneration else { return }   // output of an engine that was replaced
        outputBuffer.append(data)
        while let newline = outputBuffer.firstIndex(of: 0x0A) {
            let lineData = outputBuffer.subdata(in: outputBuffer.startIndex..<newline)
            outputBuffer.removeSubrange(outputBuffer.startIndex...newline)
            guard let line = String(data: lineData, encoding: .utf8)?
                .trimmingCharacters(in: .whitespacesAndNewlines) else { continue }
            if line.hasPrefix("STROM_URL="), serverURL == nil,
               let printed = URL(string: String(line.dropFirst("STROM_URL=".count))),
               let origin = AppDelegate.origin(of: printed) {
                // printed = http://127.0.0.1:<port>/?k=<the engine's own launch key>
                serverURL = origin
                handshakeReady()
                // Fallback (no STROM_HANDSHAKE=ok within 5 s): the printed URL and the page's token, as before 1.2.
                DispatchQueue.main.asyncAfter(deadline: .now() + 5) { [weak self] in
                    guard let self = self, self.engineGeneration == generation, !self.handshakeAcked,
                          !self.terminating else { return }
                    NSLog("Strom: the engine didn't acknowledge the handshake; using the page's token")
                    self.loadPage(printed)
                    self.fetchToken(page: printed, base: origin, attempt: 1)
                }
            } else if line == "STROM_HANDSHAKE=ok", !handshakeAcked, !shellToken.isEmpty {
                handshakeAcked = true
                handshakeReady()
            } else if line == "STROM_ACTIVATED" {
                // AD-2: a Strom that already runs on this data folder opened our folder in its window; leave quietly
                activatedElsewhere = true
                terminating = true
                window?.orderOut(nil)
                NSApp.terminate(nil)
            } else if line == "STROM_SHOW" {
                showWindow()
            }
        }
    }

    /// AD-1, once the engine's origin is known and it accepted our handshake: the window opens the page with our
    /// own launch key, and the Shortcuts actions and the native bridges use our shellToken.
    private func handshakeReady() {
        guard handshakeAcked, let origin = serverURL else { return }
        if var comps = URLComponents(url: origin, resolvingAgainstBaseURL: false) {
            comps.queryItems = [URLQueryItem(name: "k", value: launchKey)]
            if let url = comps.url { loadPage(url) }
        }
        StromServerInfo.shared.set(base: origin, token: shellToken)
        AppleModelBridge.shared.start()   // §19.8/§19.14: no-op without FoundationModels
        NativeExtractBridge.shared.start()   // §20.6: PDFKit text for the chat index
        PowerBridge.shared.start()   // AD-7: Low Power Mode and the thermal state for the indexing (Power.swift)
    }

    /// Loads the page once per engine start (a reload after a WebContent crash reuses launchURL).
    private func loadPage(_ url: URL) {
        guard launchURL == nil else { return }
        launchURL = url
        webView.load(URLRequest(url: url))
    }

    private func serverExited(status: Int32, reason: Process.TerminationReason, generation: Int) {
        guard generation == engineGeneration else { return }   // an engine that was replaced
        // AD-2: a second copy of the app. The engine handed our folder to the Strom that already runs and exited 0
        // before it printed a URL (STROM_ACTIVATED; its line may arrive after this exit): quit quietly.
        if activatedElsewhere || (reason == .exit && status == 0 && serverURL == nil) {
            activatedElsewhere = true
            terminating = true
            window?.orderOut(nil)
            NSApp.terminate(nil)
            return
        }
        if terminating { return }
        if reason == .exit && status == 0 {
            // "Quit Strom" inside the window stops the server: quit the app too.
            NSApp.terminate(nil)
            return
        }
        // AD-4: anything else is unexpected (a crash, a signal, a failed start)
        let what = reason == .uncaughtSignal ? "signal \(status)" : "exit code \(status)"
        NSLog("Strom: the engine stopped unexpectedly (%@)", what)
        if !restartedOnce {
            restartedOnce = true
            restartServer()
        } else {
            askAfterEngineStopped(what)
        }
    }

    /// A fresh engine with a fresh handshake; the window loads its page when it is ready.
    private func restartServer() {
        #if STROM_EXPERIMENTAL
        // While serverURL is nil the bridge drops the old page's pilot-stop, so the page could not turn the camera
        // off until the restarted engine's page commits: stop it now, and show the old page that it is off.
        if pilot?.running == true {
            pilot?.stop()
            webView?.evaluateJavaScript("window.stromPilot && window.stromPilot.status({stopped: true})", completionHandler: nil)
        }
        #endif
        StromServerInfo.shared.set(base: nil, token: nil)
        try? serverInput?.fileHandleForWriting.close()
        server = nil
        serverInput = nil
        serverURL = nil
        launchURL = nil
        outputBuffer = Data()
        startServer()
    }

    /// The second unexpected exit: Restart / Show Log / Quit.
    private func askAfterEngineStopped(_ what: String) {
        let alert = NSAlert()
        alert.alertStyle = .critical
        alert.messageText = "Strom’s engine stopped unexpectedly"
        alert.informativeText = "It stopped with \(what), after it had already been restarted once.\n\nDetails are in the log:\n" + logPath
        alert.addButton(withTitle: "Restart")
        alert.addButton(withTitle: "Show Log")
        alert.addButton(withTitle: "Quit")
        let response = alert.runModal()
        if response == .alertFirstButtonReturn {
            restartServer()
            return
        }
        if response == .alertSecondButtonReturn { showLog() }
        terminating = true
        NSApp.terminate(nil)
    }

    /// Fallback without a handshake: reads the page's token from the strom-token meta tag of the page opened with
    /// the printed launch URL (the same way the web UI gets it) for the Shortcuts actions (§17.1) and the bridges.
    private func fetchToken(page: URL, base: URL, attempt: Int) {
        var request = URLRequest(url: page)
        request.timeoutInterval = 5
        request.cachePolicy = .reloadIgnoringLocalCacheData
        URLSession.shared.dataTask(with: request) { [weak self] data, _, _ in
            let token = data.flatMap { String(data: $0, encoding: .utf8) }.flatMap { StromServerInfo.metaToken($0) }
            DispatchQueue.main.async {
                guard let self = self, !self.terminating, !self.handshakeAcked, self.serverURL == base else { return }
                if let token = token {
                    StromServerInfo.shared.set(base: base, token: token)
                    AppleModelBridge.shared.start()   // §19.8/§19.14: no-op without FoundationModels
                    NativeExtractBridge.shared.start()   // §20.6: PDFKit text for the chat index
                    PowerBridge.shared.start()   // AD-7 (Power.swift)
                } else if attempt < 5 {
                    DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { [weak self] in
                        self?.fetchToken(page: page, base: base, attempt: attempt + 1)
                    }
                } else {
                    NSLog("Strom: couldn't read the API token; Shortcuts actions won't work")
                }
            }
        }.resume()
    }

    /// Last resort (applicationWillTerminate, when the engine still runs): blocks up to 10 s.
    private func stopServer() {
        StromServerInfo.shared.set(base: nil, token: nil)
        let process = server, input = serverInput
        server = nil
        serverInput = nil
        stopEngineProcess(process, input: input)
    }

    /// AD-4: stops the engine off the main thread, then lets the app quit (answers .terminateLater).
    private func stopEngineThenQuit() {
        terminating = true
        StromServerInfo.shared.set(base: nil, token: nil)
        let process = server, input = serverInput
        server = nil
        serverInput = nil
        DispatchQueue.global(qos: .userInitiated).async {
            stopEngineProcess(process, input: input)
            DispatchQueue.main.async { NSApp.reply(toApplicationShouldTerminate: true) }
        }
    }

    /// GET /api/jobs (about 1 s): how many operations are queued, running, paused or waiting; nil without an answer.
    private func runningJobCount(_ info: StromServerInfo.Info, completion: @escaping (Int?) -> Void) {
        guard var comps = URLComponents(url: info.base, resolvingAgainstBaseURL: false) else { completion(nil); return }
        comps.path = "/api/jobs"
        comps.percentEncodedQuery = nil
        comps.fragment = nil
        guard let url = comps.url else { completion(nil); return }
        var request = URLRequest(url: url)
        request.timeoutInterval = 1
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.setValue(info.token, forHTTPHeaderField: "X-Strom-Token")
        URLSession.shared.dataTask(with: request) { data, response, _ in
            var count: Int?
            if (response as? HTTPURLResponse)?.statusCode == 200, let data = data,
               let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
               let jobs = object["jobs"] as? [[String: Any]] {
                let unfinished: Set<String> = ["queued", "running", "paused", "waiting"]
                count = jobs.filter { unfinished.contains(($0["state"] as? String) ?? "") }.count
            }
            DispatchQueue.main.async { completion(count) }
        }.resume()
    }

    private func confirmQuit(running count: Int) -> Bool {
        let alert = NSAlert()
        alert.alertStyle = .warning
        alert.messageText = count == 1
            ? "1 operation is still running. Quit anyway?"
            : "\(count) operations are still running. Quit anyway?"
        alert.informativeText = "Unfinished copies are stopped and partly copied files removed."
        alert.addButton(withTitle: "Quit")
        alert.addButton(withTitle: "Cancel")
        return alert.runModal() == .alertFirstButtonReturn
    }

    private func fail(_ message: String) {
        guard !terminating else { return }
        terminating = true
        let alert = NSAlert()
        alert.alertStyle = .critical
        alert.messageText = "Strom can't open"
        alert.informativeText = message + "\n\nDetails are in the log:\n" + logPath
        alert.addButton(withTitle: "Quit")
        alert.addButton(withTitle: "Show Log")
        if alert.runModal() == .alertSecondButtonReturn { showLog() }
        NSApp.terminate(nil)   // applicationShouldTerminate stops the engine
    }

    /// Selects the log in Finder (its folder when there is no log yet).
    private func showLog() {
        let target = FileManager.default.fileExists(atPath: logPath) ? logPath : (logPath as NSString).deletingLastPathComponent
        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: target)])
    }

    /// n random bytes as lowercase hex (SecRandomCopyBytes); nil when the system gives none.
    private static func randomHex(_ count: Int) -> String? {
        var bytes = [UInt8](repeating: 0, count: count)
        guard SecRandomCopyBytes(kSecRandomDefault, count, &bytes) == errSecSuccess else { return nil }
        return bytes.map { String(format: "%02x", $0) }.joined()
    }

    /// http://127.0.0.1:<port>/ of a launch URL: scheme, host and port, no path or query.
    private static func origin(of url: URL) -> URL? {
        guard let scheme = url.scheme, let host = url.host, let port = url.port else { return nil }
        return URL(string: "\(scheme)://\(host):\(port)/")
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
        // WP N: Cut, Copy, Paste, Select All, Undo and Redo go to a native text field (a sheet, a panel, an alert)
        // when it has the keyboard focus, not to the page (EditMenu.swift)
        if let action = info.nativeFallback, nativeTextResponder() != nil {
            NSApp.sendAction(action, to: nil, from: sender)
            return
        }
        runCommand(info.id, arg: info.arg, nativeFallback: info.nativeFallback, viaKey: viaKey)
    }

    @objc func showAbout(_ sender: Any?) {
        if pageReady { runCommand("about") } else { NSApp.orderFrontStandardAboutPanel(nil) }
    }

    func validateMenuItem(_ menuItem: NSMenuItem) -> Bool {
        if menuItem.action == #selector(menuCommand(_:)) {
            guard let command = menuItem.representedObject as? MenuCommand else { return pageReady }
            return validatePageItem(menuItem, command)   // EditMenu.swift
        }
        return true
    }

    // MARK: - WKScriptMessageHandler

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
        // AD-8: only Strom's own page talks to the shell: the main frame, on the engine's origin (not a file
        // previewed in a frame, not a page the window was sent to)
        let frame = message.frameInfo
        guard frame.isMainFrame, let base = serverURL,
              frame.securityOrigin.protocol == base.scheme,
              frame.securityOrigin.host == base.host,
              frame.securityOrigin.port == base.port else { return }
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
        case "spacecam":
            // E9: the tree opened or closed; pinch and twist from the shell only where the page has no gesture events
            webView.spaceCamActive = (body["active"] as? Bool) ?? false
            webView.spaceCamPinch = webView.spaceCamActive && ((body["pinch"] as? Bool) ?? false)
        case "haptic":
            Trackpad.haptic(body["kind"] as? String ?? "tick")   // Trackpad.swift
        case "fda-help":
            showFullDiskAccessHelp(nil)   // FullDiskAccess.swift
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
        // AD-1: no address on this Mac leaves the window. The engine's own (always http://127.0.0.1:<port>) would
        // take the page's token to the browser and its history: the preview's image, video and PDF addresses are
        // /api/raw?…&t=<token>, valid for the engine's whole run. WebKit's "Open Image in New Window" ends here,
        // and so do the old page's frames while the engine restarts (serverURL is nil then, so decidePolicyFor
        // no longer knows them as the engine's).
        if AppDelegate.isLoopbackAddress(url) {
            NSLog("Strom: did not open a local address (127.0.0.1, localhost) outside the window")
            return
        }
        NSWorkspace.shared.open(url)
    }

    /// Whether a web address names this Mac: localhost (and *.localhost), 127.0.0.0/8, 0.0.0.0, ::, ::1 or an
    /// IPv4-mapped loopback address, also in the spellings a browser turns into 127.0.0.1 (127.1, 0x7f.0.0.1,
    /// 2130706433), with or without a final dot. inet_aton reads those spellings the way browsers do.
    private static func isLoopbackAddress(_ url: URL) -> Bool {
        guard var host = url.host?.lowercased(), !host.isEmpty else { return false }
        if host.hasPrefix("["), host.hasSuffix("]") { host = String(host.dropFirst().dropLast()) }
        while host.hasSuffix(".") { host.removeLast() }
        if host == "localhost" || host.hasSuffix(".localhost") { return true }
        var v4 = in_addr()
        if inet_aton(host, &v4) != 0 {
            let a = UInt32(bigEndian: v4.s_addr)
            return a >> 24 == 127 || a == 0
        }
        var v6 = in6_addr()
        if inet_pton(AF_INET6, host, &v6) == 1 {
            let b = withUnsafeBytes(of: &v6) { Array($0) }
            let zeroTo = { (n: Int) in b[0..<n].allSatisfy { $0 == 0 } }
            if zeroTo(15), b[15] <= 1 { return true }                                   // :: and ::1
            if zeroTo(10), b[10] == 0xff, b[11] == 0xff {                               // ::ffff:a.b.c.d
                return b[12] == 127 || b[12...15].allSatisfy { $0 == 0 }
            }
        }
        return false
    }

    func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) {
        pageReady = false  // new document: wait for native.js to say "ready" again
        pageMenuState = PageMenuState()
        self.webView.spaceCamActive = false   // E9: a new page has no tree open
        self.webView.spaceCamPinch = false
        quickLook.close()
        #if STROM_EXPERIMENTAL
        // A new page starts with Pilot off and offers no way to stop a camera it did not start (a reload after a
        // WebContent crash, the page of a restarted engine, WebKit's Reload): the camera goes off with the old page.
        pilot?.stop()
        #endif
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
        #if STROM_EXPERIMENTAL
        pilot?.stop()   // the page that started it is gone; the camera does not wait for the reload
        #endif
        if let url = launchURL { webView.load(URLRequest(url: url)) }   // the launch key stays valid for the run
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

/// AD-4: closes the engine's stdin, sends SIGTERM, waits up to 10 s (its ordered shutdown takes at most about
/// 3 s), then SIGKILL. Blocks; not tied to the main actor, so it can run on a background queue.
private func stopEngineProcess(_ process: Process?, input: Pipe?) {
    try? input?.fileHandleForWriting.close()
    guard let process = process, process.isRunning else { return }
    process.terminate()  // SIGTERM: the server saves, removes instance.json and exits
    let deadline = Date().addingTimeInterval(10)
    while process.isRunning && Date() < deadline { usleep(20_000) }
    if process.isRunning { kill(process.processIdentifier, SIGKILL) }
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
