import Cocoa
import UniformTypeIdentifiers
import WebKit

/// The native look of the Strom window (DESIGN §22).
///
/// * The window has a full-size content view, a transparent title bar and an empty unified toolbar, so the traffic
///   lights sit where Finder's do and the window gets macOS 26's larger corner radius. The page's own toolbar is drawn
///   in the title-bar band; dragging and double-clicking it are done here from rectangles the page reports
///   (glass.js → `chrome`), because the web view covers the title bar.
/// * Behind the transparent web view: on macOS 26+ a real Liquid Glass panel (NSGlassEffectView) under the sidebar,
///   floating 8 pt inside the window over the desktop-tinted window material; on macOS 12–15 the classic sidebar
///   material (NSVisualEffectView .sidebar). The page paints everything else opaque.
/// * SF Symbols and the system's file icons are drawn here and handed to the page as PNG data (`symbols`), because
///   WebKit cannot draw them. SF Symbols may be used in apps for Apple platforms (SF Symbols licence).
/// * Reduce Transparency, Increase Contrast, the accent and selection colours and full screen are sent to the page
///   (StromGlass.update) when they change. `defaults write cz.strom.app NativeGlass -bool NO` turns the glass off.
/// * All of this is the "Mac" look (Settings › General › Look, the default). "Classic" is the window of 1.1.x: a
///   standard title bar with the title, no toolbar, an opaque web view and no glass. `setLook` switches live, both
///   ways (the page sends `look`); the stored setting `look` (cz.strom.app defaults) is read at launch.
final class NativeChrome: NSObject {
    let container = FlippedView()
    private let base = NSVisualEffectView()
    private var glass: NSView?
    private weak var window: NSWindow?
    private weak var webView: StromWebView?
    private var observers: [NSObjectProtocol] = []
    private var appearanceObservation: NSKeyValueObservation?

    enum Glass: String { case liquid, vibrancy, off }
    let mode: Glass

    enum Look: String { case mac, classic }
    private(set) var look: Look
    private var classicUnderPage: NSColor?      // the web view's own under-page colour, given back in Classic

    /// The stored setting (Settings › General › Look), as the engine keeps it in the cz.strom.app defaults domain.
    static func storedLook() -> Look {
        Look(rawValue: (UserDefaults.standard.string(forKey: "look") ?? "").lowercased()) ?? .mac
    }

    override init() {
        look = NativeChrome.storedLook()
        // NativeGlass: NO = no glass (solid sidebar); "vibrancy" = the macOS 12–15 look on any macOS (for comparison)
        let setting = UserDefaults.standard.object(forKey: "NativeGlass")
        let text = (setting as? String)?.lowercased()
        if (setting as? Bool) == false || ["no", "false", "0", "off"].contains(text ?? "") {
            mode = .off
        } else if text == "vibrancy" {
            mode = .vibrancy
        } else if #available(macOS 26.0, *), NativeChrome.hasGlassView {
            mode = .liquid
        } else {
            mode = .vibrancy
        }
        super.init()
    }

    /// NSGlassEffectView exists in the SDK this was compiled with (Swift 6.2 = the macOS 26 SDK) and at run time.
    static var hasGlassView: Bool {
        #if compiler(>=6.2)
        return NSClassFromString("NSGlassEffectView") != nil
        #else
        return false
        #endif
    }

    // MARK: - Window

    /// The web view goes into `container` (in both looks: it is an invisible plain view, so Classic looks exactly like
    /// the 1.1.x window, and switching never re-parents the web view); then the chrome of the current look.
    func install(in window: NSWindow, webView: StromWebView) {
        self.window = window
        self.webView = webView
        container.frame = NSRect(origin: .zero, size: window.contentRect(forFrameRect: window.frame).size)
        container.autoresizingMask = [.width, .height]
        container.wantsLayer = true
        webView.frame = container.bounds
        webView.autoresizingMask = [.width, .height]
        container.addSubview(webView)
        window.contentView = container
        if #available(macOS 12.0, *) { classicUnderPage = webView.underPageBackgroundColor }
        if look == .mac { installMac() }

        let nc = NotificationCenter.default
        observers.append(NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.accessibilityDisplayOptionsDidChangeNotification, object: nil, queue: .main) { [weak self] _ in
                self?.sendState()
            })
        observers.append(nc.addObserver(forName: NSColor.systemColorsDidChangeNotification, object: nil, queue: .main) { [weak self] _ in
            self?.sendState()
        })
        for name in [NSWindow.didEnterFullScreenNotification, NSWindow.didExitFullScreenNotification] {
            observers.append(nc.addObserver(forName: name, object: window, queue: .main) { [weak self] _ in self?.sendState() })
        }
        appearanceObservation = NSApp.observe(\.effectiveAppearance, options: [.new]) { [weak self] _, _ in
            DispatchQueue.main.async { self?.sendState() }
        }
    }

    // MARK: - Look: Mac (this file's chrome) or Classic (the plain 1.1.x window), switched live

    /// Settings › General › Look, sent by the page (native.js → "look") after it switched itself.
    func setLook(_ value: String) {
        let l = Look(rawValue: value.lowercased()) ?? .mac
        guard l != look, let window = window else { look = l; return }
        look = l
        let frame = window.frame      // the window keeps its place and size; only the content area changes
        if l == .mac { installMac() } else { removeMac() }
        settle(window, frame)
        // AppKit adjusts the frame for a new toolbar on the next turn of the run loop: keep the place and size then too
        DispatchQueue.main.async { [weak self, weak window] in
            if let self = self, let window = window, self.look == l { self.settle(window, frame) }
        }
        refreshUserScript()
        sendState()
    }

    /// The frame as before the switch, and the content view re-tiled to the new title bar: when only the title-bar
    /// style changes and the frame stays the same, AppKit leaves the content view where it was (seen on macOS 26).
    private func settle(_ window: NSWindow, _ frame: NSRect) {
        if window.frame != frame { window.setFrame(frame, display: true) }
        let size = window.contentRect(forFrameRect: window.frame).size
        if let content = window.contentView, content.frame != NSRect(origin: .zero, size: size) {
            content.frame = NSRect(origin: .zero, size: size)
        }
    }

    /// Full-size content, transparent title bar with an empty unified toolbar, glass behind the transparent web view.
    private func installMac() {
        guard let window = window, let webView = webView else { return }
        window.styleMask.insert(.fullSizeContentView)
        window.titlebarAppearsTransparent = true
        window.titleVisibility = .hidden
        let toolbar = NSToolbar(identifier: "StromToolbar")      // empty: title-bar height and traffic lights as in Finder
        toolbar.displayMode = .iconOnly
        toolbar.allowsUserCustomization = false
        window.toolbar = toolbar
        window.toolbarStyle = .unified
        window.isMovableByWindowBackground = false
        if mode != .off {
            base.frame = container.bounds
            base.autoresizingMask = [.width, .height]
            base.blendingMode = .behindWindow
            base.material = mode == .liquid ? .underWindowBackground : .sidebar
            base.state = .followsWindowActiveState
            base.isHidden = mode == .vibrancy      // shown once the page says where the sidebar is
            container.addSubview(base, positioned: .below, relativeTo: webView)
            if mode == .liquid { addGlass() }
            webView.setValue(false, forKey: "drawsBackground")     // the page decides what is opaque
            if #available(macOS 12.0, *) { webView.underPageBackgroundColor = .clear }
        }
    }

    /// Back to the 1.1.x window: standard title bar with the title, no toolbar, opaque web view, no glass, no drag areas.
    private func removeMac() {
        guard let window = window, let webView = webView else { return }
        glass?.removeFromSuperview()
        glass = nil
        base.removeFromSuperview()
        webView.setValue(true, forKey: "drawsBackground")
        if #available(macOS 12.0, *), let c = classicUnderPage { webView.underPageBackgroundColor = c }
        webView.dragRegions = []
        webView.noDragRegions = []
        window.toolbar = nil
        window.toolbarStyle = .automatic
        window.titleVisibility = .visible
        window.titlebarAppearsTransparent = false
        window.styleMask.remove(.fullSizeContentView)
    }

    private func addGlass() {
        #if compiler(>=6.2)
        if #available(macOS 26.0, *), let webView = webView {
            let g = NSGlassEffectView()
            g.style = .regular
            g.cornerRadius = 18
            g.frame = .zero
            g.autoresizingMask = [.height]
            container.addSubview(g, positioned: .below, relativeTo: webView)
            glass = g
        }
        #endif
    }

    /// A script that runs before the page's own: look.js and glass.js read it, so the first paint is already right.
    func userScript() -> WKUserScript {
        WKUserScript(source: "window.__stromLook = \"\(look.rawValue)\"; window.__stromGlass = \(stateJSON());",
                     injectionTime: .atDocumentStart, forMainFrameOnly: true)
    }

    /// A reload of the page starts in the look of now (NativeChrome adds the only user script of the window).
    private func refreshUserScript() {
        guard let ucc = webView?.configuration.userContentController else { return }
        ucc.removeAllUserScripts()
        ucc.addUserScript(userScript())
    }

    /// System Settings › Accessibility › Display › Reduce Transparency (AppKit makes the native glass solid by itself).
    /// `-StromReduceTransparency YES` (a launch argument, for screenshots and tests) does the same for this window only.
    var reduceTransparency: Bool {
        NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency || UserDefaults.standard.bool(forKey: "StromReduceTransparency")
    }

    private func applySolidIfNeeded() {
        guard look == .mac else { return }
        let solid = reduceTransparency && !NSWorkspace.shared.accessibilityDisplayShouldReduceTransparency
        glass?.isHidden = solid || (glass?.frame.width ?? 0) < 1
        base.material = solid ? .windowBackground : (mode == .liquid ? .underWindowBackground : .sidebar)
        base.blendingMode = solid ? .withinWindow : .behindWindow
        base.state = solid ? .active : .followsWindowActiveState
        if solid, mode == .liquid { base.material = .sidebar; base.blendingMode = .withinWindow; base.state = .inactive }
    }

    func sendState() {
        applySolidIfNeeded()
        guard let web = webView else { return }
        web.evaluateJavaScript("window.StromGlass && window.StromGlass.update(\(stateJSON()))", completionHandler: nil)
    }

    private func stateJSON() -> String {
        let ws = NSWorkspace.shared
        var accent = "", selection = ""
        let resolve = {
            accent = NativeChrome.hex(NSColor.controlAccentColor)
            selection = NativeChrome.hex(NSColor.selectedContentBackgroundColor)
        }
        // the appearance just set (Settings › Appearance) wins; effectiveAppearance catches up a run-loop later
        let appearance = NSApp.appearance ?? NSApp.effectiveAppearance
        if #available(macOS 11.0, *) { appearance.performAsCurrentDrawingAppearance(resolve) } else { resolve() }
        let state: [String: Any] = [
            "glass": mode.rawValue,
            "reduceTransparency": reduceTransparency,
            "increaseContrast": ws.accessibilityDisplayShouldIncreaseContrast,
            // system.js (both looks): the other Accessibility › Display switches, and the appearance the two colours
            // below were resolved for
            "differentiateWithoutColor": ws.accessibilityDisplayShouldDifferentiateWithoutColor,
            "reduceMotion": ws.accessibilityDisplayShouldReduceMotion,
            "scheme": appearance.bestMatch(from: [.aqua, .darkAqua]) == NSAppearance.Name.darkAqua ? "dark" : "light",
            "fullScreen": window?.styleMask.contains(.fullScreen) ?? false,
            "accent": accent, "selection": selection,
            "macos": ProcessInfo.processInfo.operatingSystemVersion.majorVersion
        ]
        let data = (try? JSONSerialization.data(withJSONObject: state)) ?? Data("{}".utf8)
        return String(data: data, encoding: .utf8) ?? "{}"
    }

    static func hex(_ color: NSColor) -> String {
        guard let c = color.usingColorSpace(.sRGB) else { return "" }
        return String(format: "#%02X%02X%02X", Int(round(c.redComponent * 255)), Int(round(c.greenComponent * 255)), Int(round(c.blueComponent * 255)))
    }

    // MARK: - Page → window: where the sidebar is and where the window may be dragged

    func apply(_ body: [String: Any]) {
        let rects: (Any?) -> [NSRect] = { value in
            ((value as? [Any]) ?? []).compactMap { item in
                guard let a = item as? [NSNumber], a.count == 4 else { return nil }
                return NSRect(x: a[0].doubleValue, y: a[1].doubleValue, width: a[2].doubleValue, height: a[3].doubleValue)
            }
        }
        // Classic (or a message from the Mac look that arrives after the switch): no drag areas, no glass to place
        guard look == .mac, (body["look"] as? String ?? "mac") == "mac" else {
            webView?.dragRegions = []
            webView?.noDragRegions = []
            return
        }
        webView?.dragRegions = rects(body["drag"])
        webView?.noDragRegions = rects(body["noDrag"])
        guard let raw = body["sidebar"], let sb = rects([raw]).first else { return }
        let height = container.bounds.height
        switch mode {
        case .liquid:
            // the page reports the panel's top/left/width; its height follows the window (autoresizing)
            glass?.frame = NSRect(x: sb.minX, y: sb.minY, width: sb.width, height: max(0, height - 2 * sb.minY))
            glass?.isHidden = sb.width < 1
            applySolidIfNeeded()
            if let r = body["radius"] as? NSNumber, r.doubleValue > 0 { setRadius(CGFloat(r.doubleValue)) }
        case .vibrancy:
            base.isHidden = sb.width < 1
            base.frame = NSRect(x: 0, y: 0, width: sb.maxX, height: height)
            base.autoresizingMask = [.height]
        case .off:
            break
        }
    }

    private func setRadius(_ r: CGFloat) {
        #if compiler(>=6.2)
        if #available(macOS 26.0, *), let g = glass as? NSGlassEffectView, g.cornerRadius != r { g.cornerRadius = r }
        #endif
    }

    // MARK: - SF Symbols and file icons for the page

    /// symbols: id → SF Symbol name; files: id → UTType identifier or "ext:<extension>".
    /// Answers {icons: {id: {sym, small, large}}} with PNG data URLs; unknown symbols are left out.
    static func icons(symbols: [String: String], files: [String: String]) -> [String: Any] {
        var out: [String: [String: String]] = [:]
        for (id, name) in symbols {
            if let png = symbolPNG(name) { out[id, default: [:]]["sym"] = png }
        }
        for (id, spec) in files {
            let type: UTType? = spec.hasPrefix("ext:") ? UTType(filenameExtension: String(spec.dropFirst(4))) : UTType(spec)
            guard let t = type else { continue }
            let icon = NSWorkspace.shared.icon(for: t)
            if let s = iconPNG(icon, points: 16, scale: 2) { out[id, default: [:]]["small"] = s }
            if let l = iconPNG(icon, points: 128, scale: 2) { out[id, default: [:]]["large"] = l }
        }
        return ["icons": out]
    }

    /// A white SF Symbol (hierarchical layers keep their opacity) centred in a 16 pt square, drawn at 3x: the page
    /// uses it as a mask and tints it with currentColor (monochrome template rendering, like AppKit's).
    static func symbolPNG(_ name: String, points: CGFloat = 13.5) -> String? {
        guard let symbol = NSImage(systemSymbolName: name, accessibilityDescription: nil) else { return nil }
        var config = NSImage.SymbolConfiguration(pointSize: points, weight: .regular, scale: .medium)
        if #available(macOS 12.0, *) { config = config.applying(NSImage.SymbolConfiguration(hierarchicalColor: .white)) }
        guard let img = symbol.withSymbolConfiguration(config) else { return nil }
        let box: CGFloat = 16, scale: CGFloat = 3
        return render(size: box, scale: scale) {
            var s = img.size
            let fit = min(1, box / max(s.width, s.height))
            s = NSSize(width: s.width * fit, height: s.height * fit)
            let r = NSRect(x: (box - s.width) / 2, y: (box - s.height) / 2, width: s.width, height: s.height)
            img.draw(in: r, from: .zero, operation: .sourceOver, fraction: 1)
            if #unavailable(macOS 12.0) {       // no hierarchical colour: make the template glyph white
                NSColor.white.set()
                r.fill(using: .sourceAtop)
            }
        }
    }

    static func iconPNG(_ icon: NSImage, points: CGFloat, scale: CGFloat) -> String? {
        render(size: points, scale: scale) {
            icon.draw(in: NSRect(x: 0, y: 0, width: points, height: points), from: .zero, operation: .sourceOver, fraction: 1)
        }
    }

    private static func render(size: CGFloat, scale: CGFloat, _ draw: () -> Void) -> String? {
        let px = Int(size * scale)
        guard let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: px, pixelsHigh: px, bitsPerSample: 8,
                                         samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
                                         bytesPerRow: 0, bitsPerPixel: 0) else { return nil }
        rep.size = NSSize(width: size, height: size)
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
        NSGraphicsContext.current?.imageInterpolation = .high
        draw()
        NSGraphicsContext.restoreGraphicsState()
        guard let png = rep.representation(using: .png, properties: [:]) else { return nil }
        return "data:image/png;base64," + png.base64EncodedString()
    }

    deinit {
        observers.forEach { NotificationCenter.default.removeObserver($0); NSWorkspace.shared.notificationCenter.removeObserver($0) }
    }
}

/// Top-left origin, like the page, so the rectangles it reports need no flipping.
final class FlippedView: NSView {
    override var isFlipped: Bool { true }
}

/// What a double-click on the title bar does (System Settings › Desktop & Dock › "Double-click a window's title bar to").
enum TitleBarDoubleClick {
    static func perform(on window: NSWindow) {
        let global = UserDefaults.standard.persistentDomain(forName: UserDefaults.globalDomain) ?? [:]
        switch (global["AppleActionOnDoubleClick"] as? String)?.lowercased() {
        case "minimize": window.miniaturize(nil)
        case "none", "do nothing": break
        case "fill": window.zoom(nil)
        default:
            if (global["AppleMiniaturizeOnDoubleClick"] as? Bool) == true { window.miniaturize(nil) } else { window.zoom(nil) }
        }
    }
}
