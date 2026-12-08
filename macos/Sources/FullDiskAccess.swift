import Cocoa

// AD-8 (PLAN 1.2.0, WP N): Full Disk Access guidance that does not depend on the System Settings deep link. The
// steps are in the sheet itself, so they help when a macOS release renames the pane and the link opens only the
// first page. "Reveal Strom in Finder" selects the app, so it can be dragged into the list; "Open System Settings"
// tries the deep link and else opens System Settings itself. Opened from Help › Full Disk Access… and from
// Settings › Security (the page posts {cmd:'fda-help'}).
extension AppDelegate {

    static let fullDiskAccessURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"

    @objc func showFullDiskAccessHelp(_ sender: Any?) {
        guard let window = window, window.attachedSheet == nil else { return }
        showWindow()
        let settingsApp: String
        let pane: String
        if #available(macOS 13.0, *) {
            settingsApp = "System Settings"
            pane = "System Settings › Privacy & Security › Full Disk Access"
        } else {
            settingsApp = "System Preferences"
            pane = "System Preferences › Security & Privacy › Privacy › Full Disk Access"
        }
        let alert = NSAlert()
        alert.alertStyle = .informational
        alert.messageText = "Give Strom Full Disk Access"
        alert.informativeText = """
            Without it, macOS hides some folders from Strom (Mail, Messages, Safari data, other apps’ data).

            1. Open \(pane).
            2. If Strom is in the list, turn it on. If it is not, click + and choose Strom, or drag Strom into the \
            list from the Finder window that “Reveal Strom in Finder” opens.
            3. Quit Strom and open it again: macOS applies the change at the next start.

            Strom is at \(Bundle.main.bundlePath)
            """
        alert.addButton(withTitle: "Open \(settingsApp)")
        alert.addButton(withTitle: "Reveal Strom in Finder")
        alert.addButton(withTitle: "Done")
        alert.beginSheetModal(for: window) { [weak self] response in
            if response == .alertFirstButtonReturn {
                self?.openFullDiskAccessSettings()
            } else if response == .alertSecondButtonReturn {
                NSWorkspace.shared.activateFileViewerSelecting([Bundle.main.bundleURL])
            }
        }
    }

    /// The deep link first; without it (refused, or a macOS that no longer knows it) System Settings itself.
    func openFullDiskAccessSettings() {
        if let url = URL(string: AppDelegate.fullDiskAccessURL), NSWorkspace.shared.open(url) { return }
        guard let app = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.apple.systempreferences") else {
            NSLog("Strom: System Settings could not be found")
            return
        }
        NSWorkspace.shared.openApplication(at: app, configuration: NSWorkspace.OpenConfiguration(), completionHandler: nil)
    }
}
