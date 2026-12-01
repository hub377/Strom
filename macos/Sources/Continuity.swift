import Cocoa

// v1.0 (DESIGN §19.11): Continuity Camera — "Import from iPhone or iPad"
// (Take Photo, Scan Documents, Add Sketch) into a Strom folder.
//
// AppKit mechanism (macOS 10.14+):
// * a menu item whose identifier is NSMenuItem.importFromDeviceIdentifier is
//   filled by AppKit with the devices and their import commands (File menu,
//   and the small menu the page opens through stromNative.importFromiPhone);
// * AppKit only offers the commands when the responder chain has a requestor
//   for image/PDF return types: StromWebView (the window's first responder)
//   answers validRequestor(forSendType:returnType:) with this importer;
// * the captured photo/scan arrives in readSelection(from:) — later, after
//   the user took it on the phone.
//
// Target folder: the folder the page asked for (folder context menu), else
// the page's current folder (File menu). Files are named
// "{YYYY}-{MM}-{DD} Scan.pdf" / "… Photo.jpg" (Finder-style "… 2" when the
// name exists), then the page refreshes and selects them.
final class ContinuityImporter: NSObject, NSServicesMenuRequestor {

    static let jpegType = NSPasteboard.PasteboardType("public.jpeg")
    static let heicType = NSPasteboard.PasteboardType("public.heic")
    /// Return types Strom accepts (scan → PDF, photo → JPEG/HEIC, others → JPEG).
    static let acceptedTypes: [NSPasteboard.PasteboardType] = [.pdf, jpegType, heicType, .tiff, .png]

    /// Folder chosen in the page's context menu; used by the next import
    /// within `armedLifetime` (taking a photo/scan on the phone takes a while).
    private var armedFolder: String?
    private var armedAt = Date.distantPast
    private let armedLifetime: TimeInterval = 15 * 60

    /// Asks the page for its current folder (nil when it shows no real folder).
    var currentFolder: ((@escaping (String?) -> Void) -> Void)?
    /// Files were written: (paths, folder).
    var onImported: (([String], String) -> Void)?
    /// Something went wrong (message for the user).
    var onError: ((String) -> Void)?

    // MARK: - Target folder

    func arm(folder: String) {
        armedFolder = folder
        armedAt = Date()
    }

    /// The File menu opened: an import started there goes to the current folder.
    func disarm() {
        armedFolder = nil
    }

    private func takeArmedFolder() -> String? {
        defer { armedFolder = nil }
        guard let folder = armedFolder, Date().timeIntervalSince(armedAt) < armedLifetime else { return nil }
        return folder
    }

    /// A real, existing folder (no archive member), or nil.
    static func usableFolder(_ raw: String?) -> String? {
        guard let p = raw, p.hasPrefix("/"), !p.contains("!/"), !p.contains("\u{0}") else { return nil }
        var isDir: ObjCBool = false
        guard FileManager.default.fileExists(atPath: p, isDirectory: &isDir), isDir.boolValue else { return nil }
        return p
    }

    // MARK: - Requestor (called by StromWebView.validRequestor)

    /// Strom takes data back (photo/scan) but sends nothing.
    func accepts(sendType: NSPasteboard.PasteboardType?, returnType: NSPasteboard.PasteboardType?) -> Bool {
        // "no send type" may also arrive as an empty string
        guard sendType == nil || sendType?.rawValue.isEmpty == true, let type = returnType else { return false }
        return ContinuityImporter.acceptedTypes.contains(type) || NSImage.imageTypes.contains(type.rawValue)
    }

    // NSServicesMenuRequestor: Strom has no selection to send.
    func writeSelection(to pboard: NSPasteboard, types: [NSPasteboard.PasteboardType]) -> Bool {
        false
    }

    func readSelection(from pboard: NSPasteboard) -> Bool {
        // copy the data now: the pasteboard is only valid during this call
        guard let payload = ContinuityImporter.extract(pboard) else {
            onError?("The picture from the iPhone or iPad couldn’t be read.")
            return false
        }
        if let folder = takeArmedFolder() {
            save(payload, into: folder)
        } else if let ask = currentFolder {
            ask { [weak self] folder in
                guard let self = self else { return }
                guard let target = ContinuityImporter.usableFolder(folder) else {
                    self.onError?("Open a folder in Strom first — the picture wasn’t saved.")
                    return
                }
                self.save(payload, into: target)
            }
        } else {
            onError?("Open a folder in Strom first — the picture wasn’t saved.")
            return false
        }
        return true
    }

    // MARK: - Pasteboard → file data

    struct Payload {
        let data: Data
        let ext: String     // pdf | jpg | heic | png
        let label: String   // Scan | Photo | Image
    }

    static func extract(_ pboard: NSPasteboard) -> Payload? {
        let types = pboard.types ?? []
        func data(_ type: NSPasteboard.PasteboardType) -> Data? {
            guard types.contains(type), let d = pboard.data(forType: type), !d.isEmpty else { return nil }
            return d
        }
        if let pdf = data(.pdf) { return Payload(data: pdf, ext: "pdf", label: "Scan") }
        if let jpg = data(jpegType) { return Payload(data: jpg, ext: "jpg", label: "Photo") }  // keeps EXIF
        if let heic = data(heicType) { return Payload(data: heic, ext: "heic", label: "Photo") }
        if let tiff = data(.tiff), let out = jpeg(fromImageData: tiff) { return out }
        if let png = data(.png) { return Payload(data: png, ext: "png", label: "Image") }
        if let image = NSImage(pasteboard: pboard), let tiff = image.tiffRepresentation,
           let out = jpeg(fromImageData: tiff) { return out }
        return nil
    }

    /// TIFF (or any bitmap) → JPEG; transparent areas (sketches) become white.
    static func jpeg(fromImageData data: Data) -> Payload? {
        guard let rep = NSBitmapImageRep(data: data), rep.pixelsWide > 0, rep.pixelsHigh > 0 else { return nil }
        let props: [NSBitmapImageRep.PropertyKey: Any] = [.compressionFactor: 0.9]
        if !rep.hasAlpha {
            guard let jpg = rep.representation(using: .jpeg, properties: props) else { return nil }
            return Payload(data: jpg, ext: "jpg", label: "Photo")
        }
        let w = rep.pixelsWide, h = rep.pixelsHigh
        guard let flat = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: w, pixelsHigh: h,
                                          bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                                          colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0),
              let context = NSGraphicsContext(bitmapImageRep: flat) else {
            // drawing not possible: keep the original pixels losslessly
            guard let png = rep.representation(using: .png, properties: [:]) else { return nil }
            return Payload(data: png, ext: "png", label: "Image")
        }
        flat.size = NSSize(width: w, height: h)
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = context
        NSColor.white.setFill()
        NSRect(x: 0, y: 0, width: w, height: h).fill()
        rep.draw(in: NSRect(x: 0, y: 0, width: w, height: h))
        NSGraphicsContext.restoreGraphicsState()
        guard let jpg = flat.representation(using: .jpeg, properties: props) else { return nil }
        return Payload(data: jpg, ext: "jpg", label: "Photo")
    }

    // MARK: - Writing

    private static let dayFormatter: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.calendar = Calendar(identifier: .gregorian)
        f.timeZone = TimeZone.current
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    private func save(_ payload: Payload, into folder: String) {
        do {
            let path = try ContinuityImporter.write(payload, into: folder, date: Date())
            onImported?([path], folder)
        } catch {
            onError?("The picture couldn’t be saved in “\((folder as NSString).lastPathComponent)”: \(error.localizedDescription)")
        }
    }

    /// Writes "{YYYY}-{MM}-{DD} {Label}.{ext}" (or "… {Label} 2.{ext}", …) without
    /// ever overwriting a file; returns the path.
    static func write(_ payload: Payload, into folder: String, date: Date) throws -> String {
        let base = dayFormatter.string(from: date) + " " + payload.label
        let fm = FileManager.default
        for n in 1...9999 {
            let name = n == 1 ? "\(base).\(payload.ext)" : "\(base) \(n).\(payload.ext)"
            let path = (folder as NSString).appendingPathComponent(name)
            if fm.fileExists(atPath: path) { continue }
            do {
                try payload.data.write(to: URL(fileURLWithPath: path), options: [.withoutOverwriting])
                return path
            } catch {
                if fm.fileExists(atPath: path) { continue }  // created meanwhile: next number
                throw error
            }
        }
        throw CocoaError(.fileWriteFileExists)
    }
}
