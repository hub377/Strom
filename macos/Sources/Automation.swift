import Carbon.HIToolbox
import Cocoa

// v0.7 automation in the native shell (DESIGN §16.1, §16.2, §16.5):
// strom:// links, the Finder Service "Open in Strom", the Dock menu,
// Go › Open Finder's Folder and the optional global shortcut.
//
// Safety rule for everything that arrives from outside the app (links,
// Services): it may only open, reveal or search. Nothing here runs actions,
// scripts or shortcuts, or changes files.

extension AppDelegate {

    // MARK: - strom:// links (§16.1)

    /// strom://open?path=…, strom://reveal?path=…, strom://search?path=…&q=…[&contents=1],
    /// strom://workspace?name=…
    func handleStromURL(_ url: URL) {
        guard let comps = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return }
        let action = (comps.host ?? "").lowercased()
        var query: [String: String] = [:]
        for item in comps.queryItems ?? [] where query[item.name] == nil {
            query[item.name] = item.value ?? ""
        }
        // strom://workspace?name=… (§17.4): opens a saved workspace — open only
        if action == "workspace" {
            let name = (query["name"] ?? "").replacingOccurrences(of: "+", with: " ")
                .trimmingCharacters(in: .whitespacesAndNewlines)
            guard !name.isEmpty, name.count <= 80,
                  !name.unicodeScalars.contains(where: { CharacterSet.controlCharacters.contains($0) }) else {
                NSSound.beep()
                return
            }
            enqueue("open-workspace", arg: name)
            return
        }
        guard let path = AppDelegate.safePath(query["path"]),
              // a web page must not make the automounter contact a host of its choosing
              path != "/net", !path.hasPrefix("/net/"), !path.hasPrefix("/Network/") else {
            NSSound.beep()
            return
        }
        switch action {
        case "open":
            enqueue("open-path", arg: path)
        case "reveal":
            enqueue("reveal-path", arg: path)
        case "search":
            let q = String((query["q"] ?? "").replacingOccurrences(of: "+", with: " ").prefix(500))
            let contents = ["1", "true", "yes"].contains((query["contents"] ?? "").lowercased())
            let payload: [String: Any] = ["path": path, "q": q, "contents": contents]
            guard let data = try? JSONSerialization.data(withJSONObject: payload),
                  let json = String(data: data, encoding: .utf8) else { return }
            enqueue("search-in", arg: json)
        default:
            NSSound.beep()
        }
    }

    /// An absolute, standardized path from outside input (`~` and file:// accepted), or nil.
    static func safePath(_ raw: String?) -> String? {
        guard var p = raw?.trimmingCharacters(in: .newlines), !p.isEmpty, p.utf8.count < 4096 else { return nil }
        if p.lowercased().hasPrefix("file:") {
            guard let u = URL(string: p), u.isFileURL else { return nil }
            let host = (u.host ?? "").lowercased()
            guard host.isEmpty || host == "localhost" else { return nil }
            p = u.path
        }
        p = (p as NSString).expandingTildeInPath
        guard p.hasPrefix("/"), !p.contains("\u{0}") else { return nil }
        let s = (p as NSString).standardizingPath
        return (s.hasPrefix("/") && !s.contains("\u{0}")) ? s : nil
    }

    // MARK: - Finder Service "Open in Strom" (§16.2)

    /// Selector openInStrom:userData:error: (NSMessage "openInStrom" in Info.plist).
    @objc func openInStrom(_ pboard: NSPasteboard, userData: String?,
                           error: AutoreleasingUnsafeMutablePointer<NSString?>?) {
        let options: [NSPasteboard.ReadingOptionKey: Any] = [.urlReadingFileURLsOnly: true]
        let urls = (pboard.readObjects(forClasses: [NSURL.self], options: options) as? [URL]) ?? []
        let paths = urls.filter { $0.isFileURL }.map { $0.path }
        guard !paths.isEmpty else {
            error?.pointee = "Select a file or folder to open in Strom." as NSString
            return
        }
        for p in paths.prefix(20) { enqueue("open-path", arg: p) }
    }

    // MARK: - Dock menu (§16.5)

    @objc func applicationDockMenu(_ sender: NSApplication) -> NSMenu? {
        let menu = NSMenu()
        let newTab = NSMenuItem(title: "New Tab", action: #selector(dockNewTab(_:)), keyEquivalent: "")
        newTab.target = self
        menu.addItem(newTab)
        let finder = NSMenuItem(title: "Open Finder’s Folder", action: #selector(openFindersFolder(_:)), keyEquivalent: "")
        finder.target = self
        menu.addItem(finder)
        let ask = NSMenuItem(title: "Ask Strom…", action: #selector(dockAsk(_:)), keyEquivalent: "")
        ask.target = self
        menu.addItem(ask)
        let chat = NSMenuItem(title: "Chat with Strom…", action: #selector(dockChat(_:)), keyEquivalent: "")
        chat.target = self
        menu.addItem(chat)

        func add(_ title: String, _ path: String) {
            let item = NSMenuItem(title: title, action: #selector(dockOpen(_:)), keyEquivalent: "")
            item.target = self
            item.representedObject = path
            item.toolTip = path
            let icon = NSWorkspace.shared.icon(forFile: path)
            icon.size = NSSize(width: 16, height: 16)
            item.image = icon
            menu.addItem(item)
        }
        let fm = FileManager.default
        let pins = dockPins.filter { fm.fileExists(atPath: $0.path) }
        if !pins.isEmpty {
            menu.addItem(.separator())
            for p in pins { add(p.name, p.path) }
        }
        let pinned = Set(pins.map { $0.path })
        let recent = dockRecent.filter { !pinned.contains($0) && fm.fileExists(atPath: $0) }
        if !recent.isEmpty {
            menu.addItem(.separator())
            let header = NSMenuItem(title: "Recent Folders", action: nil, keyEquivalent: "")
            header.isEnabled = false
            menu.addItem(header)
            for p in recent {
                let name = p == "/" ? "Macintosh HD" : (p as NSString).lastPathComponent
                add(name, p)
            }
        }
        return menu
    }

    @objc func dockNewTab(_ sender: Any?) {
        enqueue("new-tab")
    }

    /// v1.0 (§19.5): Dock › Ask Strom… → page command `mind-ask`
    @objc func dockAsk(_ sender: Any?) {
        enqueue("mind-ask")
    }

    /// v1.1 (§20.6): Dock › Chat with Strom… → page command `mind-chat-open` (always opens, never toggles)
    @objc func dockChat(_ sender: Any?) {
        enqueue("mind-chat-open")
    }

    @objc func dockOpen(_ sender: NSMenuItem) {
        guard let path = sender.representedObject as? String, path.hasPrefix("/") else { return }
        enqueue("open-path", arg: path)
    }

    // MARK: - Go › Open Finder's Folder (§16.5)

    @objc func openFindersFolder(_ sender: Any?) {
        let source = """
        tell application "Finder"
            if (count of Finder windows) > 0 then
                return POSIX path of (target of front Finder window as alias)
            else
                return POSIX path of (desktop as alias)
            end if
        end tell
        """
        guard let script = NSAppleScript(source: source) else { return }
        var errorInfo: NSDictionary?
        let result = script.executeAndReturnError(&errorInfo)
        if errorInfo == nil, let raw = result.stringValue, let path = AppDelegate.safePath(raw) {
            enqueue("open-path", arg: path)
            return
        }
        let number = (errorInfo?[NSAppleScript.errorNumber] as? NSNumber)?.intValue ?? 0
        let message = (errorInfo?[NSAppleScript.errorMessage] as? String) ?? "Finder didn’t answer."
        let alert = NSAlert()
        alert.messageText = "Couldn’t get the folder of the front Finder window"
        if number == -1743 {
            alert.informativeText = "Allow Strom to control Finder in System Settings › Privacy & Security › Automation, then try again."
        } else {
            alert.informativeText = message + " (The front window may show a search, Recents or another place that isn’t a folder.)"
        }
        NSApp.activate(ignoringOtherApps: true)
        alert.runModal()
    }

    // MARK: - Global shortcut (§16.5; Carbon hot keys need no Accessibility permission)

    /// value: "off" | "ctrl-opt-cmd-s" | "ctrl-opt-cmd-f" | "ctrl-opt-cmd-o" (setting globalHotkey).
    /// The same key with ⇧ added opens the front Finder window's folder.
    func setGlobalHotkey(_ value: String) {
        guard value != currentHotkey else { return }
        currentHotkey = value
        for ref in hotKeyRefs { UnregisterEventHotKey(ref) }
        hotKeyRefs.removeAll()

        let all = UInt32(controlKey | optionKey | cmdKey)
        let keys: [String: (code: UInt32, mods: UInt32)] = [
            "ctrl-opt-cmd-s": (UInt32(kVK_ANSI_S), all),
            "ctrl-opt-cmd-f": (UInt32(kVK_ANSI_F), all),
            "ctrl-opt-cmd-o": (UInt32(kVK_ANSI_O), all),
        ]
        guard let key = keys[value] else { return }
        installHotKeyHandler()
        var failed: OSStatus = noErr
        for (id, extra) in [(UInt32(1), UInt32(0)), (UInt32(2), UInt32(shiftKey))] {
            var ref: EventHotKeyRef?
            let hotKeyID = EventHotKeyID(signature: OSType(0x5354_524D), id: id)   // 'STRM'
            let status = RegisterEventHotKey(key.code, key.mods | extra, hotKeyID,
                                             GetApplicationEventTarget(), 0, &ref)
            if status == noErr, let ref = ref { hotKeyRefs.append(ref) } else { failed = status }
        }
        if failed != noErr {
            NSLog("Strom: global shortcut %@ not registered (OSStatus %d)", value, Int(failed))
            if hotKeyRefs.isEmpty { currentHotkey = "off" }   // a later push can retry
        }
    }

    private func installHotKeyHandler() {
        guard hotKeyHandler == nil else { return }
        var spec = EventTypeSpec(eventClass: OSType(kEventClassKeyboard), eventKind: UInt32(kEventHotKeyPressed))
        let me = Unmanaged.passUnretained(self).toOpaque()
        var handler: EventHandlerRef?
        let status = InstallEventHandler(GetApplicationEventTarget(), { _, event, userData -> OSStatus in
            guard let event = event, let userData = userData else { return OSStatus(eventNotHandledErr) }
            var hotKeyID = EventHotKeyID()
            let err = GetEventParameter(event, EventParamName(kEventParamDirectObject), EventParamType(typeEventHotKeyID),
                                        nil, MemoryLayout<EventHotKeyID>.size, nil, &hotKeyID)
            guard err == noErr else { return err }
            let delegate = Unmanaged<AppDelegate>.fromOpaque(userData).takeUnretainedValue()
            let withShift = hotKeyID.id == 2
            DispatchQueue.main.async { delegate.hotKeyPressed(withShift: withShift) }
            return noErr
        }, 1, &spec, me, &handler)
        if status == noErr { hotKeyHandler = handler }
    }

    func hotKeyPressed(withShift: Bool) {
        showWindow()
        if withShift { openFindersFolder(nil) }
    }
}
