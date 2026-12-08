import Cocoa
import Quartz
import WebKit
import UniformTypeIdentifiers

/// The web view of the Strom window. On top of WKWebView it makes Strom a
/// real drag & drop partner of Finder and other apps (DESIGN §15.1):
///
/// * **Drag out** – the page cancels its HTML5 drag and posts `drag-out`
///   with the selected paths; the next `mouseDragged` starts a native
///   dragging session with one file URL per item.
/// * **Drop in** – file URLs dragged onto the window (from other apps or
///   from Strom itself) go to `stromNative.dragOver/drop`, which pick the
///   target folder under the pointer and start a copy/move job.
///   Drags without file URLs (text into a field, the page's own HTML5 drags
///   of archive members) are left to WebKit.
final class StromWebView: WKWebView {

    /// Set from the page's `drag-out` message; consumed by the next mouseDragged.
    var pendingDragPaths: [String]? {
        didSet { pendingDragTime = Date() }
    }
    private var pendingDragTime = Date.distantPast

    /// The source object of drags that start here (a separate object so
    /// WebKit's own NSDraggingSource methods of WKWebView stay untouched).
    private lazy var fileDragSource = FileDragSource(view: self)

    // Destination state of the current file drag
    private var dropSequence: Int?          // NSDraggingInfo.draggingSequenceNumber
    private var dropPaths: [String] = []
    private var dropTargetOK = false        // last answer of stromNative.dragOver
    private var dropTargetIsChat = false    // the page said the drop attaches to the chat (nothing is copied or moved)
    private var lastOverPoint = NSPoint(x: -1, y: -1)
    private var lastOverCopy = false
    private var overRequest = 0             // ignores late evaluateJavaScript answers

    /// Native Quick Look (§17.2). The web view is the window's first
    /// responder, so QLPreviewPanel asks it first for a controller.
    weak var quickLook: QuickLookController?
    private var quickLookOwned = false

    /// Continuity Camera (§19.11): AppKit offers "Import from iPhone or iPad"
    /// only when the responder chain has a requestor for image/PDF data.
    weak var continuity: ContinuityImporter?

    override init(frame: CGRect, configuration: WKWebViewConfiguration) {
        super.init(frame: frame, configuration: configuration)
        // WebKit registers its own types; make sure file URLs are among them.
        var types = registeredDraggedTypes
        if !types.contains(.fileURL) { types.append(.fileURL) }
        registerForDraggedTypes(types)
    }

    required init?(coder: NSCoder) {
        super.init(coder: coder)
        var types = registeredDraggedTypes
        if !types.contains(.fileURL) { types.append(.fileURL) }
        registerForDraggedTypes(types)
    }

    // MARK: - Quick Look panel control (§17.2)
    // WebKit may control the panel for its own previews: pass on to it
    // (only if WKWebView implements the method) when Strom doesn't want it.

    override func acceptsPreviewPanelControl(_ panel: QLPreviewPanel!) -> Bool {
        if MainActor.assumeIsolated({ quickLook?.accepts(panel) ?? false }) { return true }
        if WKWebView.instancesRespond(to: #selector(NSObject.acceptsPreviewPanelControl(_:))) {
            return super.acceptsPreviewPanelControl(panel)
        }
        return false
    }

    override func beginPreviewPanelControl(_ panel: QLPreviewPanel!) {
        let handled = MainActor.assumeIsolated { () -> Bool in
            if let ql = quickLook, ql.accepts(panel) {
                quickLookOwned = true
                ql.begin(panel)
                return true
            }
            quickLookOwned = false
            return false
        }
        if handled { return }
        if WKWebView.instancesRespond(to: #selector(NSObject.beginPreviewPanelControl(_:))) {
            super.beginPreviewPanelControl(panel)
        }
    }

    override func endPreviewPanelControl(_ panel: QLPreviewPanel!) {
        let handled = MainActor.assumeIsolated { () -> Bool in
            guard quickLookOwned else { return false }
            quickLookOwned = false
            quickLook?.end(panel)
            return true
        }
        if handled { return }
        if WKWebView.instancesRespond(to: #selector(NSObject.endPreviewPanelControl(_:))) {
            super.endPreviewPanelControl(panel)
        }
    }

    // MARK: - Continuity Camera requestor (§19.11)

    override func validRequestor(forSendType sendType: NSPasteboard.PasteboardType?,
                                 returnType: NSPasteboard.PasteboardType?) -> Any? {
        if let importer = continuity, importer.accepts(sendType: sendType, returnType: returnType) {
            return importer
        }
        return super.validRequestor(forSendType: sendType, returnType: returnType)
    }

    // MARK: - WebKit's own context menu (AD-1)

    /// WebKit's items that hand an element's address to another app, a file or the pasteboard (identifiers as
    /// WebKit names them; Copy Image puts the image's address on the pasteboard next to the picture). The
    /// preview's image, video and PDF addresses carry the page's token (/api/raw?…&t=<token>), valid for the
    /// engine's whole run; it must stay in the window. ⌘C still copies the selected files.
    private static let addressMenuItems: Set<String> = [
        "WKMenuItemIdentifierOpenLinkInNewWindow", "WKMenuItemIdentifierOpenImageInNewWindow",
        "WKMenuItemIdentifierOpenMediaInNewWindow", "WKMenuItemIdentifierOpenFrameInNewWindow",
        "WKMenuItemIdentifierDownloadLinkedFile", "WKMenuItemIdentifierDownloadImage",
        "WKMenuItemIdentifierDownloadMedia", "WKMenuItemIdentifierCopyLink", "WKMenuItemIdentifierCopyMediaLink",
        "WKMenuItemIdentifierCopyImage",
    ]
    /// Present when the menu is about a link or a video or audio element: WebKit's Share menu then offers its
    /// address too (for a plain image it offers only the picture, and for selected text only the text).
    private static let linkOrMediaMenuItems: Set<String> = [
        "WKMenuItemIdentifierOpenLinkInNewWindow", "WKMenuItemIdentifierCopyLink",
        "WKMenuItemIdentifierDownloadLinkedFile", "WKMenuItemIdentifierOpenMediaInNewWindow",
        "WKMenuItemIdentifierCopyMediaLink", "WKMenuItemIdentifierDownloadMedia",
    ]

    /// The page's own menus (list, sidebar, tabs) cancel the event; WebKit shows its menu everywhere else, the
    /// preview's image and video included. Its Open … in New Window would also be refused by
    /// AppDelegate.openOutside; Copy Image, Copy Video Address, Share and Download would not, so they go here.
    override func willOpenMenu(_ menu: NSMenu, with event: NSEvent) {
        super.willOpenMenu(menu, with: event)
        let ids = menu.items.map { $0.identifier?.rawValue ?? "" }
        let shareShowsAddress = ids.contains { StromWebView.linkOrMediaMenuItems.contains($0) }
        for item in menu.items {
            let id = item.identifier?.rawValue ?? ""
            let isShare = id == "WKMenuItemIdentifierShareMenu"
            if StromWebView.addressMenuItems.contains(id) || (shareShowsAddress && isShare) { menu.removeItem(item) }
        }
        // no separator left at the top, at the bottom or twice in a row
        var afterSeparator = true
        for item in menu.items {
            if item.isSeparatorItem && afterSeparator { menu.removeItem(item) }
            afterSeparator = item.isSeparatorItem
        }
        if let last = menu.items.last, last.isSeparatorItem { menu.removeItem(last) }
    }

    // MARK: - Drag out (NSDraggingSource via FileDragSource)

    // MARK: - Title-bar band (DESIGN §22): the page's toolbar sits where the title bar is

    /// Where a click moves the window, and the controls inside those areas (page coordinates, top-left origin);
    /// reported by glass.js. Empty while a dialog or menu is open.
    var dragRegions: [NSRect] = []
    var noDragRegions: [NSRect] = []

    private func pagePoint(_ event: NSEvent) -> NSPoint {
        let p = convert(event.locationInWindow, from: nil)
        return NSPoint(x: p.x, y: isFlipped ? p.y : bounds.height - p.y)
    }

    func isWindowDragPoint(_ p: NSPoint) -> Bool {
        dragRegions.contains { $0.contains(p) } && !noDragRegions.contains { $0.contains(p) }
    }

    override func mouseDown(with event: NSEvent) {
        pendingDragPaths = nil  // a stale request must never start a later drag
        if let window = window, isWindowDragPoint(pagePoint(event)) {
            if event.clickCount == 2 {
                TitleBarDoubleClick.perform(on: window)
            } else {
                window.performDrag(with: event)
            }
            return
        }
        super.mouseDown(with: event)
    }

    override func mouseUp(with event: NSEvent) {
        pendingDragPaths = nil
        super.mouseUp(with: event)
    }

    override func mouseDragged(with event: NSEvent) {
        super.mouseDragged(with: event)
        guard let paths = pendingDragPaths, !paths.isEmpty,
              Date().timeIntervalSince(pendingDragTime) < 3 else { return }
        pendingDragPaths = nil

        let fm = FileManager.default
        let existing = paths.filter { fm.fileExists(atPath: $0) }
        guard !existing.isEmpty else { return }

        let origin = convert(event.locationInWindow, from: nil)
        let iconSize: CGFloat = 32
        let genericIcon = NSWorkspace.shared.icon(for: .item)
        var items: [NSDraggingItem] = []
        for (index, path) in existing.enumerated() {
            let item = NSDraggingItem(pasteboardWriter: NSURL(fileURLWithPath: path))
            // real icons for the first items only: icon(forFile:) is slow for thousands of files
            let icon = index < 50 ? NSWorkspace.shared.icon(forFile: path) : genericIcon
            icon.size = NSSize(width: iconSize, height: iconSize)
            let offset = CGFloat(min(index, 6)) * 4
            let frame = NSRect(x: origin.x - iconSize / 2 + offset,
                               y: origin.y - iconSize / 2 + (isFlipped ? offset : -offset),
                               width: iconSize, height: iconSize)
            item.setDraggingFrame(frame, contents: icon)
            items.append(item)
        }
        fileDragSource.startPoint = event.locationInWindow
        let session = beginDraggingSession(with: items, event: event, source: fileDragSource)
        session.animatesToStartingPositionsOnCancelOrFail = true
        session.draggingFormation = .pile
    }

    /// Called by FileDragSource when a session that started here ended.
    fileprivate func fileDragEnded(operation: NSDragOperation, startPoint: NSPoint) {
        evaluateJavaScript("window.stromNative && window.stromNative.dragEnd ? window.stromNative.dragEnd(\(operation.rawValue)) : null",
                           completionHandler: nil)
        // AppKit's drag loop swallowed the mouse-up: give WebKit one so the
        // page doesn't think the button is still pressed (no stray drags).
        if let window = window,
           let up = NSEvent.mouseEvent(with: .leftMouseUp, location: startPoint, modifierFlags: [],
                                       timestamp: ProcessInfo.processInfo.systemUptime,
                                       windowNumber: window.windowNumber, context: nil,
                                       eventNumber: 0, clickCount: 1, pressure: 0) {
            super.mouseUp(with: up)
        }
    }

    // MARK: - Trackpad bridge for the Tree (E9, PLAN 1.3.0; Trackpad.swift)
    // AppKit's smart zoom, force click and swipe never reach a web page; while the tree is open they go to
    // StromSpaceCam.gesture (spacecam.js) instead of WebKit, and so do pinch and twist when the page asked for them
    // (no gesture events of its own). With the tree closed WebKit gets everything as before.

    /// The tree is open (the page's {cmd:'spacecam', active}); false again for every new page.
    var spaceCamActive = false
    /// The page wants pinch and twist from the shell too ({cmd:'spacecam', pinch}).
    var spaceCamPinch = false

    override func smartMagnify(with event: NSEvent) {
        guard spaceCamActive else { super.smartMagnify(with: event); return }
        sendGesture("smartMagnify", event, value: 0, phase: "end")
    }

    override func quickLook(with event: NSEvent) {
        guard spaceCamActive else { super.quickLook(with: event); return }
        sendGesture("quickLook", event, value: 0, phase: "end")
    }

    override func swipe(with event: NSEvent) {
        // AppKit: deltaX 1 is a swipe to the left; the page counts left as -1
        guard spaceCamActive, event.deltaX != 0 else { super.swipe(with: event); return }
        sendGesture("swipe", event, value: event.deltaX > 0 ? -1 : 1, phase: "end")
    }

    override func magnify(with event: NSEvent) {
        guard spaceCamActive, spaceCamPinch else { super.magnify(with: event); return }
        sendGesture("magnify", event, value: Double(event.magnification), phase: Trackpad.phase(event))
    }

    override func rotate(with event: NSEvent) {
        // AppKit: degrees counterclockwise; the page counts clockwise
        guard spaceCamActive, spaceCamPinch else { super.rotate(with: event); return }
        sendGesture("rotate", event, value: -Double(event.rotation), phase: Trackpad.phase(event))
    }

    private func sendGesture(_ kind: String, _ event: NSEvent, value: Double, phase: String) {
        let p = convert(event.locationInWindow, from: nil)
        let zoom = pageZoom > 0 ? pageZoom : 1
        let x = Double(p.x / zoom)
        let y = Double((isFlipped ? p.y : bounds.height - p.y) / zoom)
        guard x.isFinite, y.isFinite, value.isFinite else { return }
        let script = "window.StromSpaceCam && window.StromSpaceCam.gesture ? window.StromSpaceCam.gesture('\(kind)', \(x), \(y), \(value), '\(phase)') : false"
        evaluateJavaScript(script, completionHandler: nil)
    }

    // MARK: - Drop in (NSDraggingDestination)

    /// File paths on the dragging pasteboard (cached per drag), [] for other drags.
    private func filePaths(_ sender: NSDraggingInfo) -> [String] {
        if dropSequence == sender.draggingSequenceNumber { return dropPaths }
        dropSequence = sender.draggingSequenceNumber
        dropTargetOK = false; dropTargetIsChat = false
        lastOverPoint = NSPoint(x: -1, y: -1)
        let options: [NSPasteboard.ReadingOptionKey: Any] = [.urlReadingFileURLsOnly: true]
        let urls = sender.draggingPasteboard.readObjects(forClasses: [NSURL.self], options: options) as? [URL] ?? []
        dropPaths = urls.filter { $0.isFileURL }.map { $0.path }
        return dropPaths
    }

    private func isInternal(_ sender: NSDraggingInfo) -> Bool {
        (sender.draggingSource as? FileDragSource) === fileDragSource
    }

    /// Files from other apps are copied; inside Strom ⌥ copies, otherwise move.
    private func wantsCopy(_ sender: NSDraggingInfo) -> Bool {
        !isInternal(sender) || NSEvent.modifierFlags.contains(.option)
    }

    /// Window coordinates → CSS px of the page (top-left origin).
    private func pagePoint(_ sender: NSDraggingInfo) -> NSPoint {
        let p = convert(sender.draggingLocation, from: nil)
        let y = isFlipped ? p.y : bounds.height - p.y
        let zoom = pageZoom > 0 ? pageZoom : 1
        return NSPoint(x: p.x / zoom, y: y / zoom)
    }

    private func currentOperation(_ sender: NSDraggingInfo) -> NSDragOperation {
        guard dropTargetOK else { return [] }
        // honour what the source allows (Finder with ⌘ offers only .generic, some apps only .move)
        let mask = sender.draggingSourceOperationMask
        // attaching to the chat moves nothing: show the copy cursor
        let preferCopy = dropTargetIsChat || wantsCopy(sender)
        let order: [NSDragOperation] = preferCopy ? [.copy, .generic, .move] : [.move, .generic, .copy]
        return order.first { mask.contains($0) } ?? []
    }

    private func askDragOver(_ sender: NSDraggingInfo) {
        let point = pagePoint(sender)
        let copy = wantsCopy(sender)
        if point == lastOverPoint && copy == lastOverCopy { return }
        lastOverPoint = point
        lastOverCopy = copy
        overRequest += 1
        let request = overRequest
        let script = "window.stromNative && window.stromNative.dragOver ? window.stromNative.dragOver(\(point.x), \(point.y), \(isInternal(sender)), \(copy)) : null"
        evaluateJavaScript(script) { [weak self] result, _ in
            guard let self = self, request == self.overRequest else { return }
            let answer = result as? [String: Any]
            self.dropTargetOK = answer != nil
            self.dropTargetIsChat = (answer?["chat"] as? Bool) ?? false
        }
    }

    private func clearDropState(notifyPage: Bool) {
        if notifyPage {
            evaluateJavaScript("window.stromNative && window.stromNative.dragExit ? window.stromNative.dragExit() : null",
                               completionHandler: nil)
        }
        overRequest += 1
        dropSequence = nil
        dropPaths = []
        dropTargetOK = false; dropTargetIsChat = false
        lastOverPoint = NSPoint(x: -1, y: -1)
    }

    /// WKWebView implements most destination methods itself; call super only where it does.
    private func superHandles(_ selector: Selector) -> Bool {
        WKWebView.instancesRespond(to: selector)
    }

    override func draggingEntered(_ sender: NSDraggingInfo) -> NSDragOperation {
        if filePaths(sender).isEmpty {
            return superHandles(#selector(NSDraggingDestination.draggingEntered(_:))) ? super.draggingEntered(sender) : []
        }
        askDragOver(sender)
        return currentOperation(sender)
    }

    override func draggingUpdated(_ sender: NSDraggingInfo) -> NSDragOperation {
        if filePaths(sender).isEmpty {
            return superHandles(#selector(NSDraggingDestination.draggingUpdated(_:))) ? super.draggingUpdated(sender) : []
        }
        askDragOver(sender)
        return currentOperation(sender)
    }

    override func draggingExited(_ sender: NSDraggingInfo?) {
        if let sender = sender, filePaths(sender).isEmpty {
            if superHandles(#selector(NSDraggingDestination.draggingExited(_:))) { super.draggingExited(sender) }
            return
        }
        clearDropState(notifyPage: true)
    }

    override func prepareForDragOperation(_ sender: NSDraggingInfo) -> Bool {
        if filePaths(sender).isEmpty {
            return superHandles(#selector(NSDraggingDestination.prepareForDragOperation(_:))) ? super.prepareForDragOperation(sender) : false
        }
        return dropTargetOK
    }

    override func performDragOperation(_ sender: NSDraggingInfo) -> Bool {
        let paths = filePaths(sender)
        if paths.isEmpty {
            return superHandles(#selector(NSDraggingDestination.performDragOperation(_:))) ? super.performDragOperation(sender) : false
        }
        guard dropTargetOK,
              let data = try? JSONSerialization.data(withJSONObject: paths),
              let list = String(data: data, encoding: .utf8) else { clearDropState(notifyPage: true); return false }
        let point = pagePoint(sender)
        let script = "window.stromNative && window.stromNative.drop ? window.stromNative.drop(\(list), \(point.x), \(point.y), \(isInternal(sender)), \(wantsCopy(sender))) : false"
        evaluateJavaScript(script, completionHandler: nil)
        return true
    }

    override func concludeDragOperation(_ sender: NSDraggingInfo?) {
        if let sender = sender, filePaths(sender).isEmpty {
            if superHandles(#selector(NSDraggingDestination.concludeDragOperation(_:))) { super.concludeDragOperation(sender) }
            return
        }
        clearDropState(notifyPage: false)
    }

    override func draggingEnded(_ sender: NSDraggingInfo) {
        let wasFileDrag = dropSequence == sender.draggingSequenceNumber && !dropPaths.isEmpty
        if superHandles(#selector(NSDraggingDestination.draggingEnded(_:))) { super.draggingEnded(sender) }
        if wasFileDrag { clearDropState(notifyPage: true) }
    }
}

/// NSDraggingSource of the file drags StromWebView starts.
final class FileDragSource: NSObject, NSDraggingSource {
    private weak var view: StromWebView?
    var startPoint = NSPoint.zero  // window coordinates of the drag start

    init(view: StromWebView) {
        self.view = view
        super.init()
    }

    func draggingSession(_ session: NSDraggingSession,
                         sourceOperationMaskFor context: NSDraggingContext) -> NSDragOperation {
        switch context {
        case .outsideApplication:
            return [.copy, .move, .generic]  // Finder decides by its rules / modifier keys
        case .withinApplication:
            return [.move, .copy]
        @unknown default:
            return [.copy]
        }
    }

    func draggingSession(_ session: NSDraggingSession, endedAt screenPoint: NSPoint, operation: NSDragOperation) {
        let target = view
        let point = startPoint
        DispatchQueue.main.async {
            target?.fileDragEnded(operation: operation, startPoint: point)
        }
    }
}
