import Foundation
#if STROM_EXPERIMENTAL && canImport(FoundationModels)
import FoundationModels
#endif

// v1.0 (DESIGN §19.8, §19.14 "Apple on-device bridge"): the "apple" model provider. The Go server
// queues requests for the on-device model (internal/ai AppleBridge); the
// native shell registers its capability and long-polls them:
//
//   POST /api/mind/apple          {available, models:["apple-on-device"], embed:false}
//   GET  /api/mind/apple/next?wait=25 → 200 {id, op:"chat"|"embed", model, system, user, schema?, texts?}
//                                   or 204 (also: empty / {} ) when nothing is queued
//   POST /api/mind/apple/result   {id, text} | {id, error}
//
// The on-device model is used only when this SDK has FoundationModels and
// the Mac runs macOS 26+ with Apple Intelligence on; everything else reports
// "unavailable" and never crashes. JSON in answers is validated server-side.
//
// Language models are experimental: only a build made with STROM_EXPERIMENTAL=1 has
// this bridge. A normal build compiles the stub at the end of this file, which does nothing.
#if STROM_EXPERIMENTAL
final class AppleModelBridge: @unchecked Sendable {
    static let shared = AppleModelBridge()

    static let modelName = "apple-on-device"
    private let lock = NSLock()
    private var started = false
    private let session: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 75
        config.timeoutIntervalForResource = 120
        config.waitsForConnectivity = false
        return URLSession(configuration: config)
    }()

    enum BridgeError: LocalizedError {
        case timeout, unsupported(String), unavailable(String)
        var errorDescription: String? {
            switch self {
            case .timeout: return "the on-device model took too long"
            case .unsupported(let what): return what
            case .unavailable(let why): return why
            }
        }
    }

    /// Starts the poll loop once (after the server's token is known).
    func start() {
        lock.lock()
        let already = started
        started = true
        lock.unlock()
        if already { return }
        Task.detached(priority: .utility) { [self] in
            await self.run()
        }
    }

    // MARK: - Availability

    /// (available, reason when not)
    static func availability() -> (Bool, String) {
        #if canImport(FoundationModels)
        if #available(macOS 26.0, *) {
            return AppleOnDeviceModel.availability()
        }
        return (false, "The on-device model needs macOS 26 or later.")
        #else
        return (false, "This build of Strom was made without Apple's FoundationModels framework.")
        #endif
    }

    /// True when a newer macOS could make the model available while Strom runs
    /// (model still downloading, Apple Intelligence switched off for now).
    private static func mayChange(_ reason: String) -> Bool {
        #if canImport(FoundationModels)
        if #available(macOS 26.0, *) {
            return !reason.contains("not eligible")
        }
        #endif
        return false
    }

    // MARK: - Loop

    private func run() async {
        var lastRegistered: Bool?
        var registeredAt = Date.distantPast
        var failures = 0
        while true {
            guard let srv = StromServerInfo.shared.current else {
                try? await Task.sleep(nanoseconds: 2_000_000_000)
                continue
            }
            let (available, reason) = AppleModelBridge.availability()
            // (re-)register when the state changed, and every 60 s while available
            // (the server forgets a shell that hasn't been seen for 90 s)
            if lastRegistered != available || Date().timeIntervalSince(registeredAt) > 60 {
                let body: [String: Any] = ["available": available,
                                           "models": available ? [AppleModelBridge.modelName] : [String](),
                                           "embed": false]
                if !available && lastRegistered != available {
                    NSLog("Strom: Apple on-device model unavailable: %@", reason)
                }
                let status = await post(srv, "/api/mind/apple", body)
                if status == 404 || status == 405 {
                    NSLog("Strom: this server has no Apple model bridge (HTTP %ld); not polling", status)
                    return
                }
                if (200..<300).contains(status) {
                    lastRegistered = available
                    registeredAt = Date()
                    failures = 0
                } else {
                    failures += 1
                    try? await Task.sleep(nanoseconds: backoff(failures))
                    continue
                }
            }
            if !available {
                if !AppleModelBridge.mayChange(reason) { return }   // older macOS / ineligible Mac: nothing to do
                try? await Task.sleep(nanoseconds: 300_000_000_000)   // look again in 5 minutes
                continue
            }

            let (status, data) = await get(srv, "/api/mind/apple/next?wait=25")
            switch status {
            case 200:
                failures = 0
                if let job = AppleJob(data) {
                    let result = await handle(job)
                    _ = await post(srv, "/api/mind/apple/result", result)
                }
            case 204:
                failures = 0
            case 404, 405:
                NSLog("Strom: this server has no Apple model queue (HTTP %ld); not polling", status)
                return
            default:
                failures += 1
                try? await Task.sleep(nanoseconds: backoff(failures))
            }
        }
    }

    private func backoff(_ failures: Int) -> UInt64 {
        let seconds = min(60.0, pow(2.0, Double(min(failures, 6))))
        return UInt64(seconds * 1_000_000_000)
    }

    struct AppleJob {
        let id: String
        let op: String
        let system: String
        let user: String
        let schema: String?

        init?(_ data: Data) {
            guard !data.isEmpty,
                  let obj = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] else { return nil }
            if let s = obj["id"] as? String, !s.isEmpty { id = s }
            else if let n = obj["id"] as? NSNumber { id = n.stringValue }
            else { return nil }
            op = (obj["op"] as? String) ?? "chat"
            system = (obj["system"] as? String) ?? ""
            user = (obj["user"] as? String) ?? (obj["prompt"] as? String) ?? ""
            if let raw = obj["schema"], !(raw is NSNull),
               JSONSerialization.isValidJSONObject(raw),
               let d = try? JSONSerialization.data(withJSONObject: raw),
               let s = String(data: d, encoding: .utf8) {
                schema = s
            } else {
                schema = nil
            }
        }
    }

    private func handle(_ job: AppleJob) async -> [String: Any] {
        guard job.op == "chat" else {
            return ["id": job.id, "error": "The on-device model doesn't provide \(job.op)."]
        }
        // the system text goes in as session instructions (higher priority than the prompt)
        var prompt = job.user
        if let schema = job.schema {
            prompt += "\n\nAnswer with one JSON value only (no prose, no code fences) that matches this JSON schema:\n" + schema
        }
        do {
            let text = try await AppleModelBridge.respond(system: job.system, prompt: prompt)
            return ["id": job.id, "text": text]
        } catch {
            let message = (error as? LocalizedError)?.errorDescription ?? String(describing: error)
            return ["id": job.id, "error": String(message.prefix(500))]
        }
    }

    /// One answer from the on-device model, bounded to 55 s (the server waits 60 s).
    /// A task group would wait for a model call that ignores cancellation, so the
    /// answer and the timer race through one continuation instead.
    static func respond(system: String, prompt: String) async throws -> String {
        #if canImport(FoundationModels)
        if #available(macOS 26.0, *) {
            let once = OnceFlag()
            return try await withCheckedThrowingContinuation { (cont: CheckedContinuation<String, Error>) in
                let work = Task.detached(priority: .utility) {
                    do {
                        let text = try await AppleOnDeviceModel.respond(system: system, prompt: prompt)
                        if once.claim() { cont.resume(returning: text) }
                    } catch {
                        if once.claim() { cont.resume(throwing: error) }
                    }
                }
                Task.detached {
                    try? await Task.sleep(nanoseconds: 55_000_000_000)
                    if once.claim() {
                        work.cancel()
                        cont.resume(throwing: BridgeError.timeout)
                    }
                }
            }
        }
        #endif
        throw BridgeError.unavailable("The on-device model is not available.")
    }

    // MARK: - HTTP

    private func request(_ srv: StromServerInfo.Info, _ path: String) -> URLRequest? {
        guard var comps = URLComponents(url: srv.base, resolvingAgainstBaseURL: false) else { return nil }
        let parts = path.split(separator: "?", maxSplits: 1, omittingEmptySubsequences: false)
        comps.path = String(parts[0])
        comps.percentEncodedQuery = parts.count > 1 ? String(parts[1]) : nil
        comps.fragment = nil
        guard let url = comps.url else { return nil }
        var req = URLRequest(url: url)
        req.setValue(srv.token, forHTTPHeaderField: "X-Strom-Token")
        req.cachePolicy = .reloadIgnoringLocalCacheData
        return req
    }

    /// HTTP status (0 = no answer).
    private func post(_ srv: StromServerInfo.Info, _ path: String, _ body: [String: Any]) async -> Int {
        guard var req = request(srv, path), JSONSerialization.isValidJSONObject(body),
              let data = try? JSONSerialization.data(withJSONObject: body) else { return 0 }
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = data
        req.timeoutInterval = 15
        do {
            let (_, response) = try await session.data(for: req)
            return (response as? HTTPURLResponse)?.statusCode ?? 0
        } catch {
            return 0
        }
    }

    /// Long poll (the server holds the request until a job arrives or its wait ends).
    private func get(_ srv: StromServerInfo.Info, _ path: String) async -> (Int, Data) {
        guard var req = request(srv, path) else { return (0, Data()) }
        req.timeoutInterval = 75
        do {
            let (data, response) = try await session.data(for: req)
            let status = (response as? HTTPURLResponse)?.statusCode ?? 0
            // an empty answer or `null` / `{}` means "nothing queued"
            if status == 200, AppleJob(data) == nil { return (204, data) }
            return (status, data)
        } catch {
            return (0, Data())
        }
    }
}

/// Lets exactly one of two racing tasks resume a continuation.
private final class OnceFlag: @unchecked Sendable {
    private let lock = NSLock()
    private var done = false
    func claim() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        if done { return false }
        done = true
        return true
    }
}

#if canImport(FoundationModels)
/// The only place that touches FoundationModels (macOS 26+).
@available(macOS 26.0, *)
enum AppleOnDeviceModel {
    static func availability() -> (Bool, String) {
        switch SystemLanguageModel.default.availability {
        case .available:
            return (true, "")
        case .unavailable(.deviceNotEligible):
            return (false, "This Mac is not eligible for Apple Intelligence.")
        case .unavailable(.appleIntelligenceNotEnabled):
            return (false, "Apple Intelligence is turned off (System Settings › Apple Intelligence & Siri).")
        case .unavailable(.modelNotReady):
            return (false, "The on-device model is still downloading.")
        case .unavailable(let other):
            return (false, "The on-device model is unavailable (\(other)).")
        }
    }

    /// Note: the on-device context is about 4,096 tokens; larger prompts throw
    /// exceededContextWindowSize and the server falls back to the next provider.
    static func respond(system: String, prompt: String) async throws -> String {
        let session = system.isEmpty ? LanguageModelSession() : LanguageModelSession(instructions: system)
        let response = try await session.respond(to: prompt)
        return response.content
    }
}
#endif
#else
final class AppleModelBridge {
    static let shared = AppleModelBridge()
    func start() {}
}
#endif
