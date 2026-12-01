import Foundation
import PDFKit

// v1.1 (DESIGN §20.1, §20.6, §20.10): the PDFKit text bridge. The Go server's
// own PDF extractor is best effort; when the native shell is there, the server
// queues PDF extraction jobs for it instead. Same long-poll shape as the Apple
// model bridge (AppleModel.swift, §19.14):
//
//   POST /api/mind/native          {pdf:true, maxPages:2000}   register (again for a new server token and every 60 s)
//   GET  /api/mind/native/next?wait=25 → 200 {id, op:"extract", kind:"pdf", path, maxPages}
//                                    or 204 (also: empty / {} / null) — every poll is the heartbeat
//   POST /api/mind/native/result   {id, pages:[{n, text}], text, pageCount, truncated} | {id, error}
//
// Contract: DESIGN §20.8 "Native PDF bridge". The server gives a job 20 s, so
// the shell stops reading after 18 s and posts what it has (truncated:true);
// at most 2000 pages and 2 MB of text (§20.1) per job;
// password-locked PDFs are answered with an error so the server can record
// the reason. PDFKit runs off the main thread (PDFDocument is not tied to the
// main thread for reading); only strings leave the worker.
final class NativeExtractBridge: @unchecked Sendable {
    static let shared = NativeExtractBridge()

    static let maxPages = 2000
    static let timeLimit: TimeInterval = 18   // the server's job timeout is 20 s (§20.8); leaves time to post
    static let maxTextBytes = 2 * 1024 * 1024      // §20.1: max 2 MB of text per file
    static let maxFileBytes: Int64 = 50 * 1024 * 1024  // §20.1: max 50 MB file size

    private let lock = NSLock()
    private var started = false
    private let session: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.timeoutIntervalForRequest = 75
        config.timeoutIntervalForResource = 120
        config.waitsForConnectivity = false
        return URLSession(configuration: config)
    }()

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

    // MARK: - Loop

    private func run() async {
        var registeredToken: String?
        var registeredAt = Date.distantPast
        var failures = 0
        while true {
            guard let srv = StromServerInfo.shared.current else {
                registeredToken = nil
                try? await Task.sleep(nanoseconds: 2_000_000_000)
                continue
            }
            // (re-)register for a new server (token changes when it restarts) and
            // every 60 s, so the server can tell the shell is still there
            if registeredToken != srv.token || Date().timeIntervalSince(registeredAt) > 60 {
                let status = await post(srv, "/api/mind/native",
                                        ["pdf": true, "maxPages": NativeExtractBridge.maxPages])
                if status == 404 || status == 405 {
                    NSLog("Strom: this server has no native extraction bridge (HTTP %ld); not polling", status)
                    return
                }
                if (200..<300).contains(status) {
                    registeredToken = srv.token
                    registeredAt = Date()
                    failures = 0
                } else {
                    failures += 1
                    try? await Task.sleep(nanoseconds: backoff(failures))
                    continue
                }
            }

            let (status, data) = await get(srv, "/api/mind/native/next?wait=25")
            switch status {
            case 200:
                failures = 0
                if let job = ExtractJob(data) {
                    let result = await NativeExtractBridge.handle(job)
                    let posted = await post(srv, "/api/mind/native/result", result)
                    if !(200..<300).contains(posted) {   // incl. 404 = job expired (20 s), 413
                        NSLog("Strom: couldn't deliver the text of %@ (HTTP %ld)", job.path, posted)
                    }
                }
            case 204:
                failures = 0
            case 404, 405:
                NSLog("Strom: this server has no native extraction queue (HTTP %ld); not polling", status)
                return
            default:
                failures += 1
                if status == 401 || status == 403 { registeredToken = nil }   // new server token: register again
                try? await Task.sleep(nanoseconds: backoff(failures))
            }
        }
    }

    private func backoff(_ failures: Int) -> UInt64 {
        let seconds = min(60.0, pow(2.0, Double(min(failures, 6))))
        return UInt64(seconds * 1_000_000_000)
    }

    struct ExtractJob {
        let id: String
        let op: String
        let kind: String
        let path: String
        let maxPages: Int

        init?(_ data: Data) {
            guard !data.isEmpty,
                  let obj = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] else { return nil }
            if let s = obj["id"] as? String, !s.isEmpty { id = s }
            else if let n = obj["id"] as? NSNumber { id = n.stringValue }
            else { return nil }
            op = (obj["op"] as? String) ?? "extract"
            kind = (obj["kind"] as? String) ?? "pdf"
            path = (obj["path"] as? String) ?? (obj["file"] as? String) ?? ""
            // the server may ask for fewer pages, never more than the shell's bound
            if let n = obj["maxPages"] as? NSNumber, n.intValue > 0 {
                maxPages = min(n.intValue, NativeExtractBridge.maxPages)
            } else {
                maxPages = NativeExtractBridge.maxPages
            }
        }
    }

    // MARK: - Extraction

    private static func handle(_ job: ExtractJob) async -> [String: Any] {
        guard job.op == "extract", job.kind == "pdf" else {
            return ["id": job.id, "error": "The Strom app can't do \(job.op) jobs for \(job.kind) files."]
        }
        let path = (job.path as NSString).expandingTildeInPath
        guard path.hasPrefix("/") else {
            return ["id": job.id, "error": "Not an absolute path."]
        }
        var isDir: ObjCBool = false
        guard FileManager.default.fileExists(atPath: path, isDirectory: &isDir), !isDir.boolValue else {
            return ["id": job.id, "error": "The file doesn't exist."]
        }
        if let size = (try? FileManager.default.attributesOfItem(atPath: path))?[.size] as? NSNumber,
           size.int64Value > maxFileBytes {
            return ["id": job.id, "error": "The file is larger than 50 MB."]
        }
        let outcome = await extract(url: URL(fileURLWithPath: path), maxPages: job.maxPages)
        if let error = outcome.error, outcome.pages.isEmpty {
            return ["id": job.id, "error": error]
        }
        let pages: [[String: Any]] = outcome.pages.map { ["n": $0.n, "text": $0.text] }
        var result: [String: Any] = [
            "id": job.id,
            "pages": pages,
            "pageCount": outcome.pageCount,
            "truncated": outcome.truncated,
        ]
        if let error = outcome.error { result["note"] = error }
        return result
    }

    struct PageText: Sendable {
        let n: Int        // 1-based page number (the `loc` "p. n" in §20.2)
        let text: String
    }

    struct Outcome: Sendable {
        var pages: [PageText] = []
        var pageCount = 0
        var truncated = false
        var error: String?
    }

    /// Collects pages on a worker thread; whoever finishes first (the worker or
    /// the 18 s timer) resumes the caller with what has been collected so far.
    private final class Collector: @unchecked Sendable {
        private let lock = NSLock()
        private var outcome = Outcome()
        private var finished = false

        var isFinished: Bool {
            lock.lock()
            defer { lock.unlock() }
            return finished
        }

        func update(_ change: (inout Outcome) -> Void) {
            lock.lock()
            defer { lock.unlock() }
            if !finished { change(&outcome) }
        }

        /// The final outcome for the first caller, nil for the second.
        func finish(_ change: ((inout Outcome) -> Void)? = nil) -> Outcome? {
            lock.lock()
            defer { lock.unlock() }
            if finished { return nil }
            change?(&outcome)
            finished = true
            return outcome
        }
    }

    static func extract(url: URL, maxPages: Int) async -> Outcome {
        let collector = Collector()
        return await withCheckedContinuation { (cont: CheckedContinuation<Outcome, Never>) in
            DispatchQueue.global(qos: .utility).async {
                NativeExtractBridge.readPages(url: url, maxPages: maxPages, into: collector)
                if let done = collector.finish() { cont.resume(returning: done) }
            }
            DispatchQueue.global(qos: .utility).asyncAfter(deadline: .now() + NativeExtractBridge.timeLimit) {
                let done = collector.finish { o in
                    o.truncated = true
                    if o.pages.isEmpty { o.error = "Reading the PDF took too long." }
                }
                if let done = done { cont.resume(returning: done) }
            }
        }
    }

    /// Synchronous PDFKit work (worker thread). Stops early when the timer fired.
    private static func readPages(url: URL, maxPages: Int, into collector: Collector) {
        guard let doc = PDFDocument(url: url) else {
            collector.update { $0.error = "PDFKit couldn't open the file (damaged or not a PDF)." }
            return
        }
        if doc.isLocked {
            collector.update { $0.error = "The PDF is password-protected." }
            return
        }
        let count = doc.pageCount
        collector.update { $0.pageCount = count }
        let limit = min(count, maxPages)
        var bytes = 0
        var kept = 0
        for index in 0..<limit {
            if collector.isFinished { return }
            let text: String = autoreleasepool {
                doc.page(at: index)?.string ?? ""
            }
            let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.isEmpty { continue }   // scanned page without a text layer
            var piece = trimmed
            let size = piece.utf8.count
            if bytes + size > NativeExtractBridge.maxTextBytes {
                let room = NativeExtractBridge.maxTextBytes - bytes
                piece = String(decoding: piece.utf8.prefix(max(0, room)), as: UTF8.self)
                if piece.unicodeScalars.last == "\u{FFFD}" { piece.unicodeScalars.removeLast() }   // don't end on a split scalar
                let last = PageText(n: index + 1, text: piece)
                collector.update { o in
                    if !last.text.isEmpty { o.pages.append(last) }
                    o.truncated = true
                }
                return
            }
            bytes += size
            kept += 1
            let page = PageText(n: index + 1, text: piece)
            collector.update { $0.pages.append(page) }
        }
        if count > limit { collector.update { $0.truncated = true } }
        if kept == 0 && count > 0 {
            collector.update { $0.error = "The PDF has no text layer (scanned pages?)." }
        }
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
        req.timeoutInterval = 30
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
            if status == 200, ExtractJob(data) == nil { return (204, data) }
            return (status, data)
        } catch {
            return (0, Data())
        }
    }
}
