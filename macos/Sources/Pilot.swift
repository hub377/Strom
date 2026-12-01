#if STROM_EXPERIMENTAL
import AVFoundation
import Cocoa
import Vision
import WebKit

/// Pilot (experimental): steer the tree with your hands in front of the camera.
/// Compiled only into a build made with STROM_EXPERIMENTAL=1; a normal build
/// has none of this code and never asks for the camera. There is no voice:
/// Strom does not use the microphone.
///
/// This class only looks. It sends the page the 21 points of each hand
/// (Apple's on-device hand pose); what a movement means is decided in
/// web/static/pilot.js, where it is tested without a camera.
///
/// Privacy: frames are analysed in memory and dropped. Nothing is recorded or
/// written, and nothing leaves the Mac. The camera's green light is on while
/// Pilot runs.
final class Pilot: NSObject, AVCaptureVideoDataOutputSampleBufferDelegate {
    private weak var webView: WKWebView?
    private let session = AVCaptureSession()
    private let cameraQueue = DispatchQueue(label: "cz.strom.pilot.camera", qos: .userInitiated)
    private let handRequest = VNDetectHumanHandPoseRequest()
    private var configured = false
    private var frame = 0
    private var lastCount = 0
    private(set) var running = false

    /// MediaPipe's order, which pilot.js expects.
    private static let joints: [VNHumanHandPoseObservation.JointName] = [
        .wrist, .thumbCMC, .thumbMP, .thumbIP, .thumbTip,
        .indexMCP, .indexPIP, .indexDIP, .indexTip,
        .middleMCP, .middlePIP, .middleDIP, .middleTip,
        .ringMCP, .ringPIP, .ringDIP, .ringTip,
        .littleMCP, .littlePIP, .littleDIP, .littleTip,
    ]

    init(webView: WKWebView) {
        self.webView = webView
        super.init()
        handRequest.maximumHandCount = 2
    }

    // MARK: start, stop

    func start() {
        guard !running else { return }
        running = true
        frame = 0
        startCamera()
    }

    func stop() {
        guard running else { return }
        running = false
        cameraQueue.async { [session] in if session.isRunning { session.stopRunning() } }
    }

    private func send(_ script: String) {
        DispatchQueue.main.async { [weak self] in
            self?.webView?.evaluateJavaScript("window.stromPilot && window.stromPilot." + script, completionHandler: nil)
        }
    }

    // MARK: hands

    private func startCamera() {
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized:
            runCamera()
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .video) { [weak self] ok in
                if ok { self?.runCamera() } else { self?.send("status({camera:'denied'})") }
            }
        default:
            send("status({camera:'denied'})")
        }
    }

    private func runCamera() {
        cameraQueue.async { [weak self] in
            guard let self = self, self.running else { return }
            if !self.configured {
                guard let device = AVCaptureDevice.default(for: .video),
                      let input = try? AVCaptureDeviceInput(device: device) else {
                    self.send("status({camera:'denied'})")
                    return
                }
                self.session.beginConfiguration()
                self.session.sessionPreset = .vga640x480
                if self.session.canAddInput(input) { self.session.addInput(input) }
                let output = AVCaptureVideoDataOutput()
                output.alwaysDiscardsLateVideoFrames = true
                output.setSampleBufferDelegate(self, queue: self.cameraQueue)
                if self.session.canAddOutput(output) { self.session.addOutput(output) }
                self.session.commitConfiguration()
                self.configured = true
            }
            self.session.startRunning()
        }
    }

    func captureOutput(_ output: AVCaptureOutput, didOutput sampleBuffer: CMSampleBuffer, from connection: AVCaptureConnection) {
        frame += 1
        guard running, let pixels = CMSampleBufferGetImageBuffer(sampleBuffer) else { return }
        if frame == 1 { send("status({camera:'on'})") }
        let handler = VNImageRequestHandler(cvPixelBuffer: pixels, orientation: .up, options: [:])
        guard (try? handler.perform([handRequest])) != nil else { return }
        var hands: [String] = []
        for observation in handRequest.results ?? [] {
            // a hand counts only when the points every gesture rests on are really seen
            guard let points = try? observation.recognizedPoints(.all),
                  let wrist = points[.wrist], wrist.confidence > 0.3,
                  let thumb = points[.thumbTip], thumb.confidence > 0.3,
                  let index = points[.indexTip], index.confidence > 0.3,
                  let knuckle = points[.middleMCP], knuckle.confidence > 0.3 else { continue }
            var parts: [String] = []
            for joint in Pilot.joints {
                // a joint the model is unsure of keeps the wrist's place rather than a wild guess
                let p = points[joint].flatMap { $0.confidence > 0.1 ? $0 : nil } ?? wrist
                parts.append(String(format: "[%.4f,%.4f]", 1 - p.location.x, 1 - p.location.y))   // mirrored, y down
            }
            hands.append("[" + parts.joined(separator: ",") + "]")
        }
        if hands.isEmpty && lastCount == 0 { return }
        lastCount = hands.count
        let ms = Int(Date().timeIntervalSince1970 * 1000)
        send("hands([\(hands.joined(separator: ","))],\(ms))")
    }

    /// Opens the page of System Settings where the switch for Strom is:
    /// Privacy & Security > Camera. Strom is listed there once macOS has asked.
    static func openPrivacy() {
        if let url = URL(string: "x-apple.systempreferences:com.apple.preference.security?Privacy_Camera") {
            NSWorkspace.shared.open(url)
        }
    }
}
#endif
