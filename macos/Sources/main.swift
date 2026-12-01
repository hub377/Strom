// Strom — native macOS shell.
//
// A small AppKit app that owns the window, menu bar and Dock icon, starts the
// bundled Go server (Contents/MacOS/strom-server --shell) and shows its web
// UI in a WKWebView (the system WebKit; no browser is opened).
import Cocoa

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
