// Shortcuts actions (App Intents) — DESIGN §16.3 / §17.1.
//
// The intents run inside the Strom app process (Shortcuts launches it in the
// background when needed) and talk to the app's own Go server over HTTP
// (127.0.0.1 + token, see StromServerInfo in AppDelegate.swift), so every
// change goes through the normal server paths: jobs, undo, live refresh.
// Selection and current folder come from the page (stromNative.query).
//
// Compiled only by the xcodebuild path (deployment target 13.0), which also
// extracts Metadata.appintents. The swiftc fallback passes -D STROM_NO_INTENTS
// (and targets macOS 12), so nothing below is compiled there.
#if canImport(AppIntents) && !STROM_NO_INTENTS
import AppIntents
import Cocoa
import Foundation

// MARK: - Support

/// An error whose text Shortcuts shows to the user.
struct StromIntentError: LocalizedError {
    let message: String
    init(_ message: String) { self.message = message }
    var errorDescription: String? { message }
}

@available(macOS 13, *)
enum StromAPI {

    /// Base URL + token of the running server (waits up to 10 s after launch).
    static func server() async throws -> (base: URL, token: String) {
        if let info = await StromServerInfo.shared.wait(timeout: 10) {
            return (base: info.base, token: info.token)
        }
        throw StromIntentError("Strom isn’t ready yet. Open Strom and try again.")
    }

    /// Calls the Strom API; returns the JSON object, throws the server's error text.
    static func call(_ method: String, _ path: String,
                     query: [(String, String)] = [],
                     body: [String: Any]? = nil) async throws -> [String: Any] {
        let srv = try await server()
        guard var comps = URLComponents(url: srv.base, resolvingAgainstBaseURL: false) else {
            throw StromIntentError("Invalid server address.")
        }
        comps.path = path
        if !query.isEmpty {
            // Go decodes "+" as a space: encode it (and & = ;) explicitly.
            var allowed = CharacterSet.urlQueryAllowed
            allowed.remove(charactersIn: "+&=;")
            comps.percentEncodedQuery = query.map { pair in
                pair.0 + "=" + (pair.1.addingPercentEncoding(withAllowedCharacters: allowed) ?? "")
            }.joined(separator: "&")
        }
        guard let url = comps.url else { throw StromIntentError("Invalid request.") }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.timeoutInterval = 600
        request.setValue(srv.token, forHTTPHeaderField: "X-Strom-Token")
        if let body = body {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = try JSONSerialization.data(withJSONObject: body)
        }
        let (data, response) = try await URLSession.shared.data(for: request)
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        let object = ((try? JSONSerialization.jsonObject(with: data)) as? [String: Any]) ?? [:]
        if status < 200 || status >= 300 {
            let text = (object["error"] as? String) ?? ""
            throw StromIntentError(text.isEmpty ? "Strom answered with HTTP \(status)." : text)
        }
        return object
    }

    /// Starts a job (POST /api/jobs) and waits until it has finished.
    static func runJob(_ body: [String: Any]) async throws -> [String: Any] {
        let started = try await call("POST", "/api/jobs", body: body)
        guard let id = started["id"] as? String, !id.isEmpty,
              id.unicodeScalars.allSatisfy({ CharacterSet.alphanumerics.contains($0) }) else {
            throw StromIntentError("Strom didn’t start the operation.")
        }
        let deadline = Date().addingTimeInterval(3600)
        while Date() < deadline {
            let job = try await call("GET", "/api/jobs/" + id)
            let state = (job["state"] as? String) ?? ""
            switch state {
            case "done":
                return job
            case "failed":
                let text = (job["error"] as? String) ?? ""
                throw StromIntentError(text.isEmpty ? "The operation failed." : text)
            case "cancelled":
                throw StromIntentError("The operation was cancelled in Strom.")
            case "waiting":
                throw StromIntentError("The operation is waiting for a decision in the Strom window.")
            default:
                try await Task.sleep(nanoseconds: 200_000_000)
            }
        }
        throw StromIntentError("The operation is still running in Strom.")
    }

    /// Paths of the items a job or synchronous operation produced
    /// (results[].target without error); throws the first error if none.
    static func targets(_ object: [String: Any]) throws -> [String] {
        let results = (object["results"] as? [Any]) ?? []
        var out: [String] = []
        var firstError = ""
        for case let r as [String: Any] in results {
            let error = (r["error"] as? String) ?? ""
            if !error.isEmpty {
                if firstError.isEmpty { firstError = error }
                continue
            }
            if (r["skipped"] as? Bool) == true { continue }
            if let t = r["target"] as? String, t.hasPrefix("/") { out.append(t) }
        }
        if out.isEmpty && !firstError.isEmpty { throw StromIntentError(firstError) }
        return out
    }

    /// File-system paths of Shortcuts files (fileURL required).
    static func paths(_ files: [IntentFile]) throws -> [String] {
        var out: [String] = []
        for file in files {
            guard let url = file.fileURL, url.isFileURL else {
                throw StromIntentError("Strom works with files and folders on this Mac; one of the items isn’t a file.")
            }
            out.append(url.standardizedFileURL.path)
        }
        if out.isEmpty { throw StromIntentError("No files were given.") }
        return out
    }

    static func path(_ file: IntentFile) throws -> String {
        guard let first = try paths([file]).first else { throw StromIntentError("No file was given.") }
        return first
    }

    /// Paths → Shortcuts files (missing paths and archive members are left out).
    static func files(_ paths: [String]) -> [IntentFile] {
        var out: [IntentFile] = []
        let fm = FileManager.default
        for p in paths where p.hasPrefix("/") && !p.contains("!/") {
            var isDir: ObjCBool = false
            guard fm.fileExists(atPath: p, isDirectory: &isDir) else { continue }
            out.append(IntentFile(fileURL: URL(fileURLWithPath: p, isDirectory: isDir.boolValue)))
        }
        return out
    }

    static func stringList(_ value: Any?) -> [String] {
        ((value as? [Any]) ?? []).compactMap { $0 as? String }
    }

    /// Runnable actions from GET /api/actions as (id, name).
    static func usableActions() async throws -> [(id: String, name: String)] {
        let list = try await call("GET", "/api/actions")
        var out: [(id: String, name: String)] = []
        for case let a as [String: Any] in (list["actions"] as? [Any]) ?? [] {
            guard let id = a["id"] as? String, let name = a["name"] as? String, !id.isEmpty, !name.isEmpty else { continue }
            if (a["available"] as? Bool) == false { continue }
            if let blocked = a["blocked"] as? String, !blocked.isEmpty { continue }
            out.append((id: id, name: name))
        }
        return out
    }
}

/// Questions to the web page (selection, current folder) — native.js stromNative.query.
@available(macOS 13, *)
enum StromPage {
    static func query(_ kind: String) async throws -> [String: Any] {
        let deadline = Date().addingTimeInterval(10)
        while true {
            let ready = await MainActor.run { () -> Bool in
                (NSApp.delegate as? AppDelegate)?.pageReady ?? false
            }
            if ready { break }
            if Date() > deadline { throw StromIntentError("The Strom window isn’t ready yet.") }
            try await Task.sleep(nanoseconds: 100_000_000)
        }
        guard let text = await queryJSON(kind),
              let data = text.data(using: .utf8),
              let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] else {
            throw StromIntentError("The Strom window didn’t answer.")
        }
        return object
    }

    @MainActor
    static func queryJSON(_ kind: String) async -> String? {
        guard let delegate = NSApp.delegate as? AppDelegate else { return nil }
        return await withCheckedContinuation { (continuation: CheckedContinuation<String?, Never>) in
            delegate.queryPage(kind) { result in continuation.resume(returning: result) }
        }
    }
}

// MARK: - Parameter types

@available(macOS 13, *)
enum StromConflictPolicy: String, AppEnum {
    case keepBoth = "keepboth"
    case replace
    case skip

    static var typeDisplayRepresentation: TypeDisplayRepresentation = "If an Item Exists"
    static var caseDisplayRepresentations: [StromConflictPolicy: DisplayRepresentation] = [
        .keepBoth: "Keep Both",
        .replace: "Replace",
        .skip: "Skip",
    ]
}

@available(macOS 13, *)
enum StromSearchScope: String, AppEnum {
    case names
    case contents

    static var typeDisplayRepresentation: TypeDisplayRepresentation = "Search In"
    static var caseDisplayRepresentations: [StromSearchScope: DisplayRepresentation] = [
        .names: "Names",
        .contents: "Contents",
    ]
}

/// Choices for "Run Strom Action": the names of the actions in Strom's Actions menu.
@available(macOS 13, *)
struct StromActionOptionsProvider: DynamicOptionsProvider {
    func results() async throws -> [String] {
        try await StromAPI.usableActions().map { $0.name }
    }
}

// MARK: - Intents

@available(macOS 13, *)
struct OpenFolderInStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Open Folder in Strom"
    static var description: IntentDescription = IntentDescription("Opens a folder in a new Strom tab. For a file, its folder opens with the file selected.")
    static var openAppWhenRun: Bool = true

    @Parameter(title: "Folder")
    var folder: IntentFile

    func perform() async throws -> some IntentResult {
        let path = try StromAPI.path(folder)
        await MainActor.run {
            guard let delegate = NSApp.delegate as? AppDelegate else { return }
            delegate.enqueue("open-path", arg: path)
            delegate.showWindow()
        }
        return .result()
    }
}

@available(macOS 13, *)
struct GetSelectedFilesInStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Get Selected Files in Strom"
    static var description: IntentDescription = IntentDescription("Returns the items selected in the front Strom tab (empty when nothing is selected).")

    func perform() async throws -> some IntentResult & ReturnsValue<[IntentFile]> {
        // §16.3: empty when there is no Strom window (yet)
        guard let answer = try? await StromPage.query("selection") else { return .result(value: []) }
        return .result(value: StromAPI.files(StromAPI.stringList(answer["paths"])))
    }
}

@available(macOS 13, *)
struct GetCurrentFolderInStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Get Current Folder in Strom"
    static var description: IntentDescription = IntentDescription("Returns the folder shown in the front Strom tab.")

    func perform() async throws -> some IntentResult & ReturnsValue<IntentFile> {
        let answer = try await StromPage.query("current")
        guard let path = answer["path"] as? String, let file = StromAPI.files([path]).first else {
            throw StromIntentError("The front Strom tab doesn’t show a folder.")
        }
        return .result(value: file)
    }
}

@available(macOS 13, *)
struct MoveFilesWithStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Move Files"
    static var description: IntentDescription = IntentDescription("Moves files and folders into a folder with Strom (undoable in Strom).")

    @Parameter(title: "Files")
    var files: [IntentFile]

    @Parameter(title: "Destination Folder")
    var destination: IntentFile

    @Parameter(title: "If an Item Exists", default: .keepBoth)
    var conflict: StromConflictPolicy

    func perform() async throws -> some IntentResult & ReturnsValue<[IntentFile]> {
        let sources = try StromAPI.paths(files)
        let dest = try StromAPI.path(destination)
        let job = try await StromAPI.runJob([
            "kind": "move",
            "sources": sources,
            "dest": dest,
            "conflict": conflict.rawValue,
        ])
        let produced = try StromAPI.targets(job)
        return .result(value: StromAPI.files(produced))
    }
}

@available(macOS 13, *)
struct CopyFilesWithStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Copy Files"
    static var description: IntentDescription = IntentDescription("Copies files and folders into a folder with Strom (undoable in Strom).")

    @Parameter(title: "Files")
    var files: [IntentFile]

    @Parameter(title: "Destination Folder")
    var destination: IntentFile

    @Parameter(title: "If an Item Exists", default: .keepBoth)
    var conflict: StromConflictPolicy

    func perform() async throws -> some IntentResult & ReturnsValue<[IntentFile]> {
        let sources = try StromAPI.paths(files)
        let dest = try StromAPI.path(destination)
        let job = try await StromAPI.runJob([
            "kind": "copy",
            "sources": sources,
            "dest": dest,
            "conflict": conflict.rawValue,
        ])
        let produced = try StromAPI.targets(job)
        return .result(value: StromAPI.files(produced))
    }
}

@available(macOS 13, *)
struct RenameFilesWithMaskIntent: AppIntent {
    static var title: LocalizedStringResource = "Rename Files with Mask"
    static var description: IntentDescription = IntentDescription("Renames files with Strom’s Multi-Rename mask: [N] name, [E] extension, [C] counter, [YMD] date … (one undo step in Strom).")

    @Parameter(title: "Files")
    var files: [IntentFile]

    @Parameter(title: "Name Mask", default: "[N]")
    var mask: String

    @Parameter(title: "Extension Mask", default: "[E]")
    var extensionMask: String

    @Parameter(title: "Find")
    var find: String?

    @Parameter(title: "Replace With")
    var replace: String?

    @Parameter(title: "Regular Expression", default: false)
    var regex: Bool

    @Parameter(title: "Counter Start", default: 1)
    var start: Int

    @Parameter(title: "Counter Step", default: 1)
    var step: Int

    @Parameter(title: "Counter Digits", default: 1)
    var digits: Int

    func perform() async throws -> some IntentResult & ReturnsValue<[IntentFile]> {
        let paths = try StromAPI.paths(files)
        let answer = try await StromAPI.call("POST", "/api/rename/mask", body: [
            "paths": paths,
            "mask": mask,
            "ext": extensionMask,
            "find": find ?? "",
            "replace": replace ?? "",
            "regex": regex,
            "start": start,
            "step": step,
            "digits": digits,
            "apply": true,
        ])
        return .result(value: StromAPI.files(StromAPI.stringList(answer["paths"])))
    }
}

@available(macOS 13, *)
struct CompressFilesWithStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Compress Files"
    static var description: IntentDescription = IntentDescription("Creates a ZIP archive of the files next to the first one.")

    @Parameter(title: "Files")
    var files: [IntentFile]

    @Parameter(title: "Archive Name")
    var name: String?

    func perform() async throws -> some IntentResult & ReturnsValue<IntentFile> {
        let sources = try StromAPI.paths(files)
        let dest = (sources[0] as NSString).deletingLastPathComponent
        let job = try await StromAPI.runJob([
            "kind": "compress",
            "sources": sources,
            "dest": dest,
            "name": name ?? "",
        ])
        guard let created = job["path"] as? String, let file = StromAPI.files([created]).first else {
            throw StromIntentError("The archive wasn’t created.")
        }
        return .result(value: file)
    }
}

@available(macOS 13, *)
struct ExtractArchiveWithStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Extract Archive"
    static var description: IntentDescription = IntentDescription("Extracts an archive into a new folder (next to the archive unless a destination is given).")

    @Parameter(title: "Archive")
    var archive: IntentFile

    @Parameter(title: "Destination Folder")
    var destination: IntentFile?

    func perform() async throws -> some IntentResult & ReturnsValue<IntentFile> {
        let archivePath = try StromAPI.path(archive)
        var body: [String: Any] = ["kind": "extract", "archive": archivePath, "mode": "folder"]
        if let destination = destination {
            let dest = try StromAPI.path(destination)
            body["dest"] = dest
        }
        let job = try await StromAPI.runJob(body)
        let created = (job["path"] as? String) ?? (job["dest"] as? String) ?? ""
        guard let file = StromAPI.files([created]).first else {
            throw StromIntentError("The archive wasn’t extracted.")
        }
        return .result(value: file)
    }
}

/// Finder's standard tag names carry their colour.
@available(macOS 13, *)
private func stromTagColor(_ name: String) -> String {
    let colors = ["red", "orange", "yellow", "green", "blue", "purple", "gray"]
    let lower = name.lowercased()
    if colors.contains(lower) { return lower }
    return lower == "grey" ? "gray" : "none"
}

@available(macOS 13, *)
private func stromTagNames(_ tags: [String]) throws -> [String] {
    let names = tags.map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }
    if names.isEmpty { throw StromIntentError("No tag names were given.") }
    return names
}

@available(macOS 13, *)
private func stromTagErrors(_ answer: [String: Any], total: Int) throws {
    let errors = (answer["errors"] as? [String: Any]) ?? [:]
    if !errors.isEmpty && errors.count >= total, let first = errors.values.first as? String {
        throw StromIntentError(first)
    }
}

@available(macOS 13, *)
struct AddTagsWithStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Add Tags"
    static var description: IntentDescription = IntentDescription("Adds Finder tags to files and folders.")

    @Parameter(title: "Files")
    var files: [IntentFile]

    @Parameter(title: "Tags")
    var tags: [String]

    func perform() async throws -> some IntentResult & ReturnsValue<[IntentFile]> {
        let paths = try StromAPI.paths(files)
        let add: [[String: Any]] = try stromTagNames(tags).map { ["name": $0, "color": stromTagColor($0)] }
        let answer = try await StromAPI.call("POST", "/api/tags/set", body: ["paths": paths, "add": add])
        try stromTagErrors(answer, total: paths.count)
        return .result(value: StromAPI.files(paths))
    }
}

@available(macOS 13, *)
struct RemoveTagsWithStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Remove Tags"
    static var description: IntentDescription = IntentDescription("Removes Finder tags from files and folders.")

    @Parameter(title: "Files")
    var files: [IntentFile]

    @Parameter(title: "Tags")
    var tags: [String]

    func perform() async throws -> some IntentResult & ReturnsValue<[IntentFile]> {
        let paths = try StromAPI.paths(files)
        let names = try stromTagNames(tags)
        let answer = try await StromAPI.call("POST", "/api/tags/set", body: ["paths": paths, "remove": names])
        try stromTagErrors(answer, total: paths.count)
        return .result(value: StromAPI.files(paths))
    }
}

@available(macOS 13, *)
struct FindFilesWithStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Find Files"
    static var description: IntentDescription = IntentDescription("Searches a folder and its subfolders by name or contents (Spotlight when available).")

    @Parameter(title: "Folder")
    var folder: IntentFile

    @Parameter(title: "Search For")
    var query: String

    @Parameter(title: "Search In", default: .names)
    var scope: StromSearchScope

    func perform() async throws -> some IntentResult & ReturnsValue<[IntentFile]> {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        if q.isEmpty { throw StromIntentError("Enter the text to search for.") }
        let dir = try StromAPI.path(folder)
        var params: [(String, String)] = [("path", dir), ("q", q), ("limit", "1000")]
        if scope == .contents { params.append(("content", "1")) }
        let answer = try await StromAPI.call("GET", "/api/search", query: params)
        var paths: [String] = []
        for case let e as [String: Any] in (answer["entries"] as? [Any]) ?? [] {
            if let p = e["path"] as? String { paths.append(p) }
        }
        return .result(value: StromAPI.files(paths))
    }
}

@available(macOS 13, *)
struct MoveFilesToTrashWithStromIntent: AppIntent {
    static var title: LocalizedStringResource = "Move Files to Trash"
    static var description: IntentDescription = IntentDescription("Moves files and folders to the Trash (undoable in Strom). Returns how many items were moved.")

    @Parameter(title: "Files")
    var files: [IntentFile]

    func perform() async throws -> some IntentResult & ReturnsValue<Int> {
        let paths = try StromAPI.paths(files)
        let answer = try await StromAPI.call("POST", "/api/trash", body: ["paths": paths])
        // Finder may trash an item without returning where it went, so count results without an error
        var trashed = 0
        var firstError = ""
        for case let r as [String: Any] in (answer["results"] as? [Any]) ?? [] {
            let error = (r["error"] as? String) ?? ""
            if error.isEmpty { trashed += 1 } else if firstError.isEmpty { firstError = error }
        }
        if trashed == 0 && !firstError.isEmpty { throw StromIntentError(firstError) }
        return .result(value: trashed)
    }
}

@available(macOS 13, *)
struct RunStromActionIntent: AppIntent {
    static var title: LocalizedStringResource = "Run Strom Action"
    static var description: IntentDescription = IntentDescription("Runs one of Strom’s actions (built-in, script or shortcut) on files and returns its output.")

    @Parameter(title: "Action", optionsProvider: StromActionOptionsProvider())
    var action: String

    @Parameter(title: "Files")
    var files: [IntentFile]?

    func perform() async throws -> some IntentResult & ReturnsValue<String> {
        let actions = try await StromAPI.usableActions()
        guard let match = actions.first(where: { $0.name == action })
            ?? actions.first(where: { $0.name.caseInsensitiveCompare(action) == .orderedSame })
            ?? actions.first(where: { $0.id == action }) else {
            throw StromIntentError("Strom has no action named “\(action)”.")
        }
        var body: [String: Any] = ["id": match.id, "confirmed": false]
        if let files = files, !files.isEmpty {
            let paths = try StromAPI.paths(files)
            body["paths"] = paths
        }
        let answer = try await StromAPI.call("POST", "/api/actions/run", body: body)
        let stdout = (answer["stdout"] as? String) ?? ""
        if (answer["ok"] as? Bool) == false {
            let code = (answer["code"] as? NSNumber)?.intValue ?? -1
            let stderr = ((answer["stderr"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            throw StromIntentError("“\(match.name)” failed (exit code \(code))" + (stderr.isEmpty ? "." : ": " + stderr))
        }
        return .result(value: stdout.trimmingCharacters(in: .newlines))
    }
}
#endif
