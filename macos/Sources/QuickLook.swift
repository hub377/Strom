import Cocoa
import Quartz

// Native Quick Look (DESIGN §17.2): the page posts {cmd:'quicklook', paths, index};
// QuickLookController drives the shared QLPreviewPanel.
//
// Panel control: QLPreviewPanel asks the responder chain of the key/main
// window for a controller (acceptsPreviewPanelControl:). The web view is the
// first responder, so StromWebView answers and forwards to this controller;
// AppDelegate (window delegate + NSApp delegate, both in the chain) answers
// the same way as a fallback.
//
// Keys while the panel is key: with one item, ←/→/↑/↓ move the selection in
// Strom (stromNative.qlMove(±1) selects the next/previous row and re-posts
// the list); with several items the panel pages through them itself.
// Space or Esc closes the panel.
final class QuickLookController: NSObject, QLPreviewPanelDataSource, QLPreviewPanelDelegate {

    private var items: [NSURL] = []
    private var startIndex = 0
    /// True between a quicklook request and endPreviewPanelControl.
    private(set) var wantsControl = false
    private(set) var inControl = false
    /// Asks the page to move its selection by ±1 (set by AppDelegate).
    var onMove: ((Int) -> Void)?
    /// Called when the panel closed (focus goes back to the main window).
    var onClose: (() -> Void)?

    /// {cmd:'quicklook', paths, index, refresh?}: toggles the panel, or with
    /// refresh only updates the items of an open panel.
    func handle(paths: [String], index: Int, refresh: Bool) {
        let fm = FileManager.default
        let existing = paths.filter { $0.hasPrefix("/") && !$0.contains("!/") && fm.fileExists(atPath: $0) }
        let panelOpen = QLPreviewPanel.sharedPreviewPanelExists() && (sharedPanel()?.isVisible ?? false)

        if refresh {
            guard panelOpen, !existing.isEmpty, let panel = sharedPanel() else { return }
            setItems(existing, index: index)
            if inControl {
                panel.reloadData()
                panel.currentPreviewItemIndex = startIndex
            }
            return
        }
        if panelOpen {
            sharedPanel()?.orderOut(nil)
            return
        }
        guard !existing.isEmpty, let panel = sharedPanel() else {
            NSSound.beep()
            return
        }
        setItems(existing, index: index)
        wantsControl = true
        panel.updateController()
        if inControl {
            panel.reloadData()
            panel.currentPreviewItemIndex = startIndex
        }
        panel.makeKeyAndOrderFront(nil)
    }

    /// The shared panel as an Optional (works whether the SDK imports
    /// +sharedPreviewPanel as QLPreviewPanel! or as non-optional).
    private func sharedPanel() -> QLPreviewPanel? {
        let panel: QLPreviewPanel? = QLPreviewPanel.shared()
        return panel
    }

    /// Closes the panel if it is open (e.g. the page navigated away).
    func close() {
        guard QLPreviewPanel.sharedPreviewPanelExists(), let panel = sharedPanel(), panel.isVisible else { return }
        panel.orderOut(nil)
    }

    private func setItems(_ paths: [String], index: Int) {
        items = paths.prefix(1000).map { NSURL(fileURLWithPath: $0) }
        startIndex = max(0, min(items.count - 1, index))
    }

    // MARK: - Panel control (called through the responder chain)

    func accepts(_ panel: QLPreviewPanel?) -> Bool {
        wantsControl
    }

    func begin(_ panel: QLPreviewPanel?) {
        guard let panel = panel else { return }
        inControl = true
        panel.dataSource = self
        panel.delegate = self
        panel.reloadData()
        panel.currentPreviewItemIndex = startIndex
    }

    func end(_ panel: QLPreviewPanel?) {
        inControl = false
        wantsControl = false
        if let panel = panel {
            panel.dataSource = nil
            panel.delegate = nil
        }
        onClose?()
    }

    // MARK: - QLPreviewPanelDataSource

    func numberOfPreviewItems(in panel: QLPreviewPanel!) -> Int {
        items.count
    }

    func previewPanel(_ panel: QLPreviewPanel!, previewItemAt index: Int) -> QLPreviewItem! {
        guard index >= 0, index < items.count else { return nil }
        return items[index]
    }

    // MARK: - QLPreviewPanelDelegate

    func previewPanel(_ panel: QLPreviewPanel!, handle event: NSEvent!) -> Bool {
        guard let event = event, event.type == .keyDown else { return false }
        let mods = event.modifierFlags.intersection([.command, .option, .control, .shift])
        switch event.keyCode {
        case 49, 53:  // Space, Esc
            guard mods.isEmpty else { return false }
            panel?.orderOut(nil)
            return true
        case 123, 126:  // ←, ↑
            guard mods.isEmpty, items.count <= 1, let move = onMove else { return false }
            move(-1)
            return true
        case 124, 125:  // →, ↓
            guard mods.isEmpty, items.count <= 1, let move = onMove else { return false }
            move(1)
            return true
        default:
            return false
        }
    }
}
