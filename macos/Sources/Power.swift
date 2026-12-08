import Foundation

// AD-7 native service "power" (PLAN 1.3.0; engine: internal/fsapi/native_services.go, internal/ai/power_native.go).
// macOS's Low Power Mode and the thermal state are not in pmset's or ioreg's output, so the shell reports them:
//
//   POST /api/native/power {lowPower: Bool, thermal: "nominal" | "fair" | "serious" | "critical"}   (shellToken)
//
// on every change (NSProcessInfoPowerStateDidChange, ProcessInfo.thermalStateDidChangeNotification) and once a
// minute; the engine forgets a report after three minutes. Strom Mind's indexing then treats Low Power Mode like
// running on battery and waits while the Mac is hot. Reading ProcessInfo needs no permission.
final class PowerBridge: @unchecked Sendable {
    static let shared = PowerBridge()

    /// The handshake's name of this service (AppDelegate.startServer).
    static let capability = "power"

    private let lock = NSLock()
    private var started = false
    private var observers: [NSObjectProtocol] = []

    /// Starts the reports once (after the server's token is known); a restarted engine gets the next one.
    func start() {
        lock.lock()
        let already = started
        started = true
        lock.unlock()
        if already { return }
        var names: [Notification.Name] = [ProcessInfo.thermalStateDidChangeNotification]
        if #available(macOS 12.0, *) {
            names.append(Notification.Name.NSProcessInfoPowerStateDidChange)
        }
        var added: [NSObjectProtocol] = []
        for name in names {
            added.append(NotificationCenter.default.addObserver(forName: name, object: nil, queue: nil) { _ in
                PowerBridge.shared.send()
            })
        }
        lock.lock()
        observers = added
        lock.unlock()
        Task.detached(priority: .utility) {
            while true {
                PowerBridge.shared.send()
                try? await Task.sleep(nanoseconds: 60_000_000_000)
            }
        }
    }

    /// ProcessInfo's thermal state as the engine names it.
    static func thermalName(_ state: ProcessInfo.ThermalState) -> String {
        switch state {
        case .nominal: return "nominal"
        case .fair: return "fair"
        case .serious: return "serious"
        case .critical: return "critical"
        @unknown default: return "nominal"
        }
    }

    private func send() {
        guard let srv = StromServerInfo.shared.current,
              var comps = URLComponents(url: srv.base, resolvingAgainstBaseURL: false) else { return }
        comps.path = "/api/native/power"
        comps.percentEncodedQuery = nil
        comps.fragment = nil
        let info = ProcessInfo.processInfo
        var lowPower = false
        if #available(macOS 12.0, *) {
            lowPower = info.isLowPowerModeEnabled
        }
        let body: [String: Any] = ["lowPower": lowPower, "thermal": PowerBridge.thermalName(info.thermalState)]
        guard let url = comps.url, let data = try? JSONSerialization.data(withJSONObject: body) else { return }
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.timeoutInterval = 5
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue(srv.token, forHTTPHeaderField: "X-Strom-Token")
        request.httpBody = data
        URLSession.shared.dataTask(with: request) { _, response, _ in
            let status = (response as? HTTPURLResponse)?.statusCode ?? 0
            if status == 404 || status == 405 {
                NSLog("Strom: this engine has no power service (HTTP %ld)", status)
            }
        }.resume()
    }
}
