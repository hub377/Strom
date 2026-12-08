import Cocoa
import UserNotifications

// v1.0 Strom Mind in the native shell (DESIGN §19.17):
// Continuity Camera glue (§19.11), Dock badge, notifications.

extension AppDelegate: NSMenuDelegate {

    // MARK: - Continuity Camera (§19.11)

    func setUpContinuity() {
        continuity.currentFolder = { [weak self] done in
            guard let self = self else { done(nil); return }
            self.queryPage("current") { json in
                var path: String?
                if let json = json, let data = json.data(using: .utf8),
                   let obj = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] {
                    path = obj["path"] as? String
                }
                done(path)
            }
        }
        continuity.onImported = { [weak self] paths, folder in
            self?.continuityImported(paths: paths, folder: folder)
        }
        continuity.onError = { [weak self] message in
            self?.continuityFailed(message)
        }
    }

    /// {cmd:'import-iphone', folder, x?, y?, rid}: shows the system's
    /// "Import from iPhone or iPad" menu at the click position (CSS px) or the
    /// mouse; the next photo/scan goes into `folder`.
    func importFromiPhone(folder raw: String?, x: Any?, y: Any?, rid: String?) {
        guard let folder = ContinuityImporter.usableFolder(raw) else {
            reply(rid, ["ok": false, "error": "Choose a folder on this Mac to import into."])
            return
        }
        continuity.arm(folder: folder)
        reply(rid, ["ok": true])   // answer first: popUp runs the menu modally

        let point: NSPoint
        if x is NSNumber, y is NSNumber {
            let zoom = webView.pageZoom > 0 ? webView.pageZoom : 1
            let px = number(x) * zoom
            let py = webView.isFlipped ? number(y) * zoom : webView.bounds.height - number(y) * zoom
            point = NSPoint(x: px, y: py)
        } else {
            point = webView.convert(window.mouseLocationOutsideOfEventStream, from: nil)
        }
        let name = folder == "/" ? "Macintosh HD" : (folder as NSString).lastPathComponent
        DispatchQueue.main.async { [weak self] in
            guard let self = self, self.window != nil else { return }
            let menu = NSMenu(title: "Import from iPhone or iPad")
            let header = NSMenuItem(title: "Import into “\(name)”", action: nil, keyEquivalent: "")
            header.isEnabled = false
            menu.addItem(header)
            menu.addItem(MainMenu.importFromDeviceItem())
            self.window.makeFirstResponder(self.webView)   // the requestor must be in the chain
            _ = menu.popUp(positioning: nil, at: point, in: self.webView)
        }
    }

    private func continuityImported(paths: [String], folder: String) {
        guard pageReady,
              let data = try? JSONSerialization.data(withJSONObject: paths),
              let list = String(data: data, encoding: .utf8) else {
            StromNotifier.shared.post(kind: "import", title: "Saved from iPhone",
                                      body: paths.map { ($0 as NSString).lastPathComponent }.joined(separator: ", "),
                                      force: true)
            return
        }
        let script = "window.stromNative && window.stromNative.imported ? window.stromNative.imported(\(list), \(js(folder))) : null"
        webView.evaluateJavaScript(script, completionHandler: nil)
    }

    private func continuityFailed(_ message: String) {
        if pageReady {
            let script = "window.strom && window.strom.toast ? window.strom.toast(\(js(message)), 'error') : null"
            webView.evaluateJavaScript(script, completionHandler: nil)
            return
        }
        let alert = NSAlert()
        alert.messageText = "Import from iPhone"
        alert.informativeText = message
        alert.addButton(withTitle: "OK")
        alert.runModal()
    }

    // NSMenuDelegate of the menu bar's menus. File: an import chosen there goes
    // to the current folder, not to a folder armed earlier by the context menu.
    // Every menu: the page says which of its commands apply now (EditMenu.swift).
    func menuWillOpen(_ menu: NSMenu) {
        if menu.title == "File" { continuity.disarm() }
        refreshMenuState()
    }

    // MARK: - Dock badge (open proposals)

    /// {cmd:'badge', count}: Dock badge = number of open proposals (0 hides it).
    /// When the count grows while Strom is in the background, a notification says so.
    func setBadge(_ count: Int) {
        let n = max(0, min(count, 1_000_000))
        let previous = badgeCount
        badgeCount = n
        NSApp.dockTile.badgeLabel = n == 0 ? nil : (n > 99 ? "99+" : String(n))
        if previous >= 0, n > previous, !NSApp.isActive {
            let added = n - previous
            StromNotifier.shared.post(kind: "proposals", title: "Strom",
                                      body: added == 1 ? "1 new proposal in the inbox" : "\(added) new proposals in the inbox",
                                      force: false)
        }
    }
}

/// Local notifications ("indexing finished", "the gardener has N proposals").
/// Authorization is requested lazily on the first notification; a refusal,
/// an ad-hoc signed build macOS won't allow, or a missing bundle identifier
/// only means no notifications — never an error.
@MainActor
final class StromNotifier {
    static let shared = StromNotifier()

    private var lastPost: [String: Date] = [:]
    private var deniedLogged = false
    private let delegate = StromNotificationDelegate()   // UNUserNotificationCenter keeps its delegate weakly

    /// UNUserNotificationCenter needs a real app bundle with an identifier.
    private var supported: Bool {
        Bundle.main.bundleIdentifier != nil && Bundle.main.bundleURL.pathExtension == "app"
    }

    /// Called at launch: notifications show while Strom is active too, and a click brings the window forward.
    func installDelegate() {
        guard supported else { return }
        UNUserNotificationCenter.current().delegate = self.delegate
    }

    /// kind: throttle key (one notification per kind per minute); force: also
    /// when Strom is the active app (otherwise the page's toast is enough).
    func post(kind: String, title: String, body: String, force: Bool) {
        let t = String(title.trimmingCharacters(in: .whitespacesAndNewlines).prefix(120))
        let b = String(body.trimmingCharacters(in: .whitespacesAndNewlines).prefix(400))
        let k = String(kind.prefix(40))
        guard !t.isEmpty, supported else { return }
        if !force && NSApp.isActive { return }
        if let last = lastPost[k], Date().timeIntervalSince(last) < 60 { return }
        lastPost[k] = Date()

        let logDenied = !deniedLogged
        deniedLogged = true
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { granted, error in
            guard granted else {
                if logDenied {
                    NSLog("Strom: notifications not allowed (%@)", error?.localizedDescription ?? "denied in System Settings")
                }
                return
            }
            let content = UNMutableNotificationContent()
            content.title = t
            if !b.isEmpty { content.body = b }
            let request = UNNotificationRequest(identifier: "strom-\(k)-\(UUID().uuidString)", content: content, trigger: nil)
            UNUserNotificationCenter.current().add(request, withCompletionHandler: nil)
        }
    }
}

/// The notification center's delegate. Without one macOS shows nothing while Strom is the active app, so a
/// notification posted with force (a picture saved from the iPhone) would be lost; a click on a notification
/// shows Strom's window.
final class StromNotificationDelegate: NSObject, UNUserNotificationCenterDelegate {
    func userNotificationCenter(_ center: UNUserNotificationCenter, willPresent notification: UNNotification,
                                withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void) {
        completionHandler([.banner, .sound])
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter, didReceive response: UNNotificationResponse,
                                withCompletionHandler completionHandler: @escaping () -> Void) {
        DispatchQueue.main.async {
            (NSApp.delegate as? AppDelegate)?.showWindow()
        }
        completionHandler()
    }
}
