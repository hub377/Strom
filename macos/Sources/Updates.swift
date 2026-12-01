// In-app updates (DESIGN §22): Sparkle's standard updater, built in only when
// scripts/build-mac.sh has a public EdDSA key (macos/sparkle-public-key) and
// compiles with -D STROM_SPARKLE. Without it this file is empty and Strom has
// no updater and no update check.
//
// The feed URL, the public key and the daily interval are in Info.plist
// (written by build-mac.sh). Sparkle verifies the feed's and the archive's
// EdDSA signatures and the Developer ID of the new app before it replaces
// Strom.app, and relaunches it.
#if STROM_SPARKLE
import Cocoa
import Security
import Sparkle

@MainActor
final class Updates: NSObject, SPUUpdaterDelegate {
    static let shared = Updates()

    private var controller: SPUStandardUpdaterController?

    /// Starts Sparkle. In a Developer ID build Sparkle asks on the second launch
    /// whether to check automatically; nothing is checked before that.
    func start() {
        guard controller == nil else { return }
        controller = SPUStandardUpdaterController(startingUpdater: true, updaterDelegate: self, userDriverDelegate: nil)
    }

    /// Strom › Check for Updates…; Sparkle enables and disables it itself.
    func menuItem() -> NSMenuItem {
        let item = NSMenuItem(title: "Check for Updates…",
                              action: #selector(SPUStandardUpdaterController.checkForUpdates(_:)),
                              keyEquivalent: "")
        item.target = controller
        return item
    }

    /// A build that is not the Developer ID release (build-strom.sh, a test
    /// build) may check when asked, never in the background, even when the
    /// release in /Applications (same bundle ID, same settings) checks daily.
    nonisolated func updater(_ updater: SPUUpdater, mayPerform updateCheck: SPUUpdateCheck) throws {
        guard updateCheck == .updatesInBackground, !Updates.isReleaseBuild() else { return }
        throw NSError(domain: "cz.strom.updates", code: 1, userInfo: [
            NSLocalizedDescriptionKey: "This build of Strom doesn’t check for updates by itself.",
        ])
    }

    /// Built for release (build-mac.sh with STROM_SIGN_IDENTITY) and signed by
    /// a team, not ad hoc.
    nonisolated static func isReleaseBuild() -> Bool {
        guard Bundle.main.object(forInfoDictionaryKey: "StromDistribution") as? String == "developer-id" else {
            return false
        }
        var code: SecCode?
        var staticCode: SecStaticCode?
        var info: CFDictionary?
        guard SecCodeCopySelf([], &code) == errSecSuccess, let code,
              SecCodeCopyStaticCode(code, [], &staticCode) == errSecSuccess, let staticCode,
              SecCodeCopySigningInformation(staticCode, SecCSFlags(rawValue: kSecCSSigningInformation), &info) == errSecSuccess,
              let team = (info as? [String: Any])?[kSecCodeInfoTeamIdentifier as String] as? String
        else { return false }
        return !team.isEmpty
    }
}
#endif
