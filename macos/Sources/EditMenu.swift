import Cocoa
import WebKit

/// What the page last reported for the menu bar (window.stromNative.menuState()): the ids of its commands that do
/// not apply now (no selection, a read-only folder, nothing to undo, …) and whether the keyboard focus is in one of
/// its text fields or a Tools dialog, where the Edit items belong to WebKit.
struct PageMenuState {
    var edit = false
    var disabled: Set<String> = []
}

// WP N (PLAN 1.2.0): the standard Edit menu and menu validation.
//
// * Cut, Copy, Paste, Select All, Undo and Redo reach a native text field first. When the key window's first
//   responder is a text view outside the page (a field in a sheet, a panel or an alert: NSText is the field editor
//   of every NSTextField and NSSearchField), the item sends its standard action down the responder chain, as in any
//   Mac app, and is validated by that chain. In the page the item goes to stromNative.run as before, which answers
//   "native" for the page's own text fields (AppDelegate.runCommand then sends the same action to WebKit).
// * Validation: an item of a page command is disabled while the page says the command does not apply. The state is
//   read each time a menu of the menu bar opens (menuWillOpen, Mind.swift) and the open menus are updated when the
//   answer arrives. A key equivalent is never refused on that state, which may be a moment old: the page decides
//   then (run answers "disabled").
extension AppDelegate {

    /// The first responder when the keyboard focus is in a native text field rather than in the page; nil otherwise.
    func nativeTextResponder() -> NSResponder? {
        guard let keyWindow = NSApp.keyWindow, let responder = keyWindow.firstResponder else { return nil }
        if let view = responder as? NSView, let web = webView, view === web || view.isDescendant(of: web) {
            return nil
        }
        return responder is NSText ? responder : nil
    }

    /// Whether the responder chain can do `action` now. The chain's own validation sees an item with that action
    /// (NSTextView looks at the item's action: Copy without a selection is disabled, Undo asks the undo manager).
    func validateStandard(_ action: Selector, _ item: NSMenuItem) -> Bool {
        guard let target = NSApp.target(forAction: action, to: nil, from: item) else { return false }
        let probe = NSMenuItem(title: item.title, action: action, keyEquivalent: "")
        if let validator = target as? NSMenuItemValidation {
            return validator.validateMenuItem(probe)
        }
        if let validator = target as? NSUserInterfaceValidations {
            return validator.validateUserInterfaceItem(probe)
        }
        return true
    }

    /// validateMenuItem for the items that run a page command (MainMenu.cmd).
    func validatePageItem(_ item: NSMenuItem, _ command: MenuCommand) -> Bool {
        if let action = command.nativeFallback, nativeTextResponder() != nil {
            return validateStandard(action, item)
        }
        guard pageReady else { return false }
        if NSApp.currentEvent?.type == .keyDown { return true }      // a key equivalent: the page decides
        if command.nativeFallback != nil && pageMenuState.edit { return true }   // a text field of the page: WebKit
        if command.id == "redo" { return false }        // the page itself has no redo (PLAN §3); text fields do
        if command.id == "close-tab" { return true }    // on the last tab it closes the window
        return !pageMenuState.disabled.contains(command.id)
    }

    /// Asks the page which commands apply now; updates the open menus when it answers.
    func refreshMenuState() {
        guard pageReady else {
            pageMenuState = PageMenuState()
            return
        }
        let script = "window.stromNative && window.stromNative.menuState ? window.stromNative.menuState() : null"
        webView.evaluateJavaScript(script) { [weak self] result, _ in
            guard let self = self, let state = result as? [String: Any] else { return }
            let ids = ((state["disabled"] as? [Any]) ?? []).compactMap { $0 as? String }
            self.pageMenuState = PageMenuState(edit: (state["edit"] as? Bool) ?? false, disabled: Set(ids))
            NSApp.mainMenu?.items.forEach { $0.submenu?.update() }
        }
    }
}
