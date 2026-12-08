import Cocoa

/// What a menu item asks the web UI to do (window.stromNative.run(id, arg)).
final class MenuCommand: NSObject {
    let id: String
    let arg: String?
    let nativeFallback: Selector?
    init(_ id: String, arg: String? = nil, native: Selector? = nil) {
        self.id = id
        self.arg = arg
        self.nativeFallback = native
    }
}

/// The menu bar, following the macOS Human Interface Guidelines and Finder's
/// layout. Shortcuts match the ones the web UI handles itself, so a key press
/// reaches the page first; the menu acts when the page didn't use the key.
@MainActor
enum MainMenu {
    private static let backspace = "\u{8}"
    private static let upArrow = "\u{F700}"
    private static let downArrow = "\u{F701}"
    private static let f1 = "\u{F704}"
    private static let f2 = "\u{F705}"
    private static let f5 = "\u{F708}"
    private static let f6 = "\u{F709}"
    private static let space = " "

    /// Continuity Camera (§19.11): AppKit fills an item with this identifier
    /// with the nearby iPhones/iPads and Take Photo / Scan Documents / Add Sketch.
    static func importFromDeviceItem() -> NSMenuItem {
        let item = NSMenuItem(title: "Import from iPhone or iPad", action: nil, keyEquivalent: "")
        item.identifier = NSMenuItem.importFromDeviceIdentifier
        return item
    }

    static func build(target: AppDelegate) -> NSMenu {
        let main = NSMenu()
        func cmd(_ title: String, _ id: String, _ key: String = "", _ mods: NSEvent.ModifierFlags = .command,
                 arg: String? = nil, native: Selector? = nil) -> NSMenuItem {
            let item = NSMenuItem(title: title, action: #selector(AppDelegate.menuCommand(_:)), keyEquivalent: key)
            item.keyEquivalentModifierMask = key.isEmpty ? [] : mods
            item.target = target
            item.representedObject = MenuCommand(id, arg: arg, native: native)
            return item
        }
        func std(_ title: String, _ action: Selector, _ key: String = "", _ mods: NSEvent.ModifierFlags = .command) -> NSMenuItem {
            let item = NSMenuItem(title: title, action: action, keyEquivalent: key)
            item.keyEquivalentModifierMask = key.isEmpty ? [] : mods
            return item
        }
        func submenu(_ title: String, _ items: [NSMenuItem]) -> NSMenuItem {
            let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
            let menu = NSMenu(title: title)
            items.forEach { menu.addItem($0) }
            menu.delegate = target   // menuWillOpen: the page's menu state (EditMenu.swift), the File menu's import
            item.submenu = menu
            main.addItem(item)
            return item
        }
        let sep = { NSMenuItem.separator() }

        // Strom
        let about = NSMenuItem(title: "About Strom", action: #selector(AppDelegate.showAbout(_:)), keyEquivalent: "")
        about.target = target
        let services = NSMenuItem(title: "Services", action: nil, keyEquivalent: "")
        let servicesMenu = NSMenu(title: "Services")
        services.submenu = servicesMenu
        NSApp.servicesMenu = servicesMenu
        var appItems: [NSMenuItem] = [about]
        #if STROM_SPARKLE
        appItems.append(Updates.shared.menuItem())   // in-app updates (Updates.swift)
        #endif
        _ = submenu("Strom", appItems + [
            sep(),
            cmd("Settings…", "settings", ","),
            cmd("Intelligence Settings…", "mind-settings"),
            sep(),
            services,
            sep(),
            std("Hide Strom", #selector(NSApplication.hide(_:)), "h"),
            std("Hide Others", #selector(NSApplication.hideOtherApplications(_:)), "h", [.command, .option]),
            std("Show All", #selector(NSApplication.unhideAllApplications(_:))),
            sep(),
            std("Quit Strom", #selector(NSApplication.terminate(_:)), "q"),
        ])

        // File
        _ = submenu("File", [
            cmd("New Tab", "new-tab", "t"),
            cmd("New Folder", "new-folder", "n", [.command, .shift]),
            cmd("New Text Document", "new-file-txt"),
            cmd("Save Tabs as Workspace…", "workspace-save", "s", [.command, .option]),
            sep(),
            importFromDeviceItem(),
            sep(),
            cmd("Open", "open", downArrow),
            cmd("Close Tab", "close-tab", "w"),
            sep(),
            cmd("Get Info", "info", "i"),
            cmd("Quick Look", "quicklook", "y"),
            cmd("Rename", "rename", f2, []),
            cmd("Duplicate", "duplicate", "d"),
            cmd("Compress to ZIP", "compress"),
            cmd("Extract to Folder", "extract-folder"),
            sep(),
            cmd("Move to Trash", "trash", backspace),
            sep(),
            cmd("Eject", "eject", "e"),
            sep(),
            cmd("Show in Finder", "reveal"),
            cmd("Open in Terminal", "terminal"),
        ])

        // Edit
        _ = submenu("Edit", [
            cmd("Undo", "undo", "z", native: Selector(("undo:"))),
            cmd("Redo", "redo", "z", [.command, .shift], native: Selector(("redo:"))),
            cmd("Undo History…", "undo-history", "z", [.command, .option]),
            sep(),
            cmd("Cut", "cut", "x", native: #selector(NSText.cut(_:))),
            cmd("Copy", "copy", "c", native: #selector(NSText.copy(_:))),
            cmd("Paste", "paste", "v", native: #selector(NSText.paste(_:))),
            cmd("Select All", "select-all", "a", native: #selector(NSText.selectAll(_:))),
            sep(),
            cmd("Copy Path", "copy-path", "c", [.command, .option]),
            cmd("Copy Path for Shell", "copy-path-quoted"),
            sep(),
            cmd("Find", "search", "f"),
            cmd("Quick Filter", "quick-filter", "s"),
        ])

        // View
        _ = submenu("View", [
            cmd("as Icons", "view-icons", "1", [.command, .option]),
            cmd("as List", "view-list", "2", [.command, .option]),
            cmd("as Details", "view-details", "3", [.command, .option]),
            sep(),
            cmd("Preview Pane", "toggle-preview", "p", [.command, .option]),
            cmd("Dual Pane", "toggle-dual", "u", [.command, .option]),
            cmd("Flat View", "toggle-branch", "b"),
            cmd("Show Hidden Files", "toggle-hidden", ".", [.command, .shift]),
            sep(),
            cmd("Tree", "toggle-tree", "t", [.command, .option]),
            experimental(cmd("Pilot: Hands in the Tree (Experimental)", "toggle-pilot", "p", [.command, .control, .option])),
            cmd("Related", "mind-related", "r", [.command, .option]),
            experimental(cmd("Chat", "mind-chat", "j", [.command, .option])),   // §20.5: ⌥⌘C is Copy Path; needs a language model
            sep(),
            cmd("Calculate Folder Sizes", "sizes"),
            cmd("Refresh", "refresh", "r"),
            sep(),
            std("Enter Full Screen", #selector(NSWindow.toggleFullScreen(_:)), "f", [.command, .control]),
        ])

        // Go › Open Finder's Folder: handled natively (Apple Events to Finder, §16.5)
        let finderFolder = NSMenuItem(title: "Open Finder’s Folder", action: #selector(AppDelegate.openFindersFolder(_:)), keyEquivalent: "f")
        finderFolder.keyEquivalentModifierMask = [.command, .shift]
        finderFolder.target = target

        // Go
        _ = submenu("Go", [
            cmd("Back", "go-back", "["),
            cmd("Forward", "go-forward", "]"),
            cmd("Enclosing Folder", "go-up", upArrow),
            sep(),
            cmd("Computer", "go-computer", "c", [.command, .shift]),
            cmd("Home", "go-home", "h", [.command, .shift]),
            cmd("Desktop", "go-desktop", "d", [.command, .shift]),
            cmd("Documents", "go-documents", "o", [.command, .shift]),
            cmd("Downloads", "go-downloads", "l", [.command, .option]),
            cmd("Applications", "go-applications", "a", [.command, .shift]),
            sep(),
            cmd("Go to Folder…", "edit-address", "g", [.command, .shift]),
            finderFolder,
            cmd("Connect to Server…", "connect", "k"),
            cmd("Open SharePoint Link…", "sharepoint-open", ""),
            sep(),
            cmd("Ask Strom…", "mind-ask", space, [.command, .shift]),
            cmd("Jump by Meaning…", "mind-jump", "p"),   // E1 quick open by meaning (⌘⇧P is the palette)
        ])

        // Tools
        _ = submenu("Tools", [
            cmd("Command Palette…", "palette", "p", [.command, .shift]),
            sep(),
            cmd("Multi-Rename…", "tool-rename", "m", [.control]),
            cmd("Compare Folders…", "tool-compare"),
            cmd("Find Duplicates…", "tool-duplicates"),
            cmd("Checksums…", "tool-checksum"),
            sep(),
            cmd("New Smart Folder…", "tool-smart"),
            cmd("Synchronize Folders…", "tool-sync"),
            cmd("Disk Usage…", "tool-usage"),
            sep(),
            cmd("Copy to Other Pane", "copy-other", f5, []),
            cmd("Move to Other Pane", "move-other", f6, []),
            sep(),
            cmd("Actions…", "tool-actions"),
            cmd("Folder Rules…", "tool-rules"),
            sep(),
            cmd("Proposals Inbox", "mind-inbox"),
            experimental(cmd("Make Context Pack…", "mind-pack")),      // for agents
            experimental(cmd("Run Gardener", "mind-garden")),          // needs a language model
        ])

        // Window
        let windowItem = submenu("Window", [
            std("Minimize", #selector(NSWindow.performMiniaturize(_:)), "m"),
            std("Zoom", #selector(NSWindow.performZoom(_:))),
            sep(),
            std("Bring All to Front", #selector(NSApplication.arrangeInFront(_:))),
        ])
        NSApp.windowsMenu = windowItem.submenu

        // Help › Full Disk Access…: the steps in a sheet, not only the System Settings link (FullDiskAccess.swift)
        let fullDiskAccess = NSMenuItem(title: "Full Disk Access…", action: #selector(AppDelegate.showFullDiskAccessHelp(_:)), keyEquivalent: "")
        fullDiskAccess.target = target

        // Help
        let helpItem = submenu("Help", [
            cmd("Keyboard Shortcuts", "help", f1, []),
            fullDiskAccess,
            sep(),
            cmd("Export Diagnostics…", "export-diagnostics", "", []),
        ])
        NSApp.helpMenu = helpItem.submenu

        return main
    }
}

/// Menu items of experimental features (language models, agents, the Pilot)
/// exist only in a build made with STROM_EXPERIMENTAL=1; in a normal build
/// they are hidden and have no shortcut.
private func experimental(_ item: NSMenuItem) -> NSMenuItem {
    #if !STROM_EXPERIMENTAL
    item.isHidden = true
    item.keyEquivalent = ""
    #endif
    return item
}
