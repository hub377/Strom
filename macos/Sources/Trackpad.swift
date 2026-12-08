import Cocoa

// E9 (PLAN 1.3.0): the trackpad bridge of the Tree. StromWebView forwards the gestures (smartMagnify, quickLook,
// swipe; magnify and rotate when the page asks); this file holds what both sides share and plays the trackpad's
// haptics when the tree asks ({cmd:'haptic', kind}, spacecam.js). NSHapticFeedbackManager needs no permission and
// does nothing on a Mac without a Force Touch trackpad, or when the user turned force click off.
@MainActor
enum Trackpad {
    /// NSEvent.phase as the page names it: 'begin' | 'change' | 'end'.
    static func phase(_ event: NSEvent) -> String {
        let p = event.phase
        if p.contains(.began) || p.contains(.mayBegin) { return "begin" }
        if p.contains(.ended) || p.contains(.cancelled) { return "end" }
        return "change"
    }

    private static var lastHaptic = Date.distantPast

    /// 'tick' (settling on a branch), 'thud' (a branch pruned), 'level' (the other face); at most one per 40 ms.
    static func haptic(_ kind: String) {
        let now = Date()
        if now.timeIntervalSince(lastHaptic) < 0.04 { return }
        lastHaptic = now
        let pattern: NSHapticFeedbackManager.FeedbackPattern
        switch kind {
        case "thud", "level": pattern = .levelChange
        default: pattern = .alignment
        }
        NSHapticFeedbackManager.defaultPerformer.perform(pattern, performanceTime: .now)
    }
}
