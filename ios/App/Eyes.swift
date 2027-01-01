import Accelerate
import AVFoundation
import UIKit

/// One of the device's cameras. It is on from the first picture until it is closed.
final class DeviceEye: NSObject, Eye, AVCaptureVideoDataOutputSampleBufferDelegate {
    private static let settles = 12 // the first pictures, which are too dark or too bright

    static func camera(_ which: String) -> AVCaptureDevice? {
        AVCaptureDevice.default(.builtInWideAngleCamera, for: .video, position: which == "back" ? .back : .front)
    }

    static var allowed: Bool { AVCaptureDevice.authorizationStatus(for: .video) == .authorized }

    /// The cameras as the program calls them.
    static var all: [String] { (camera("front") != nil ? ["camera"] : []) + (camera("back") != nil ? ["behind"] : []) }

    private let which: String
    private let work = DispatchQueue(label: "igor.camera")
    private let session = AVCaptureSession()
    private let here = NSCondition()
    private var seen = 0, last: CVPixelBuffer?, running = false

    init(_ which: String) {
        self.which = which
        super.init()
    }

    func look() -> Look {
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized: break
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .video) { _ in }
            return .no("the camera has to be allowed on the device first")
        default: return .no("the app may not use the camera: allow it in the device's settings, under Igor")
        }
        if !running, let why = begin() { return .no(why) }
        here.lock()
        defer { here.unlock() }
        let until = Date(timeIntervalSinceNow: 6), from = seen
        while seen < DeviceEye.settles || seen == from { if !here.wait(until: until) { return .no("the camera gives no picture") } }
        guard let b = last, let p = DeviceEye.pixels(b) else { return .no("the camera gives no picture") }
        return p
    }

    private func begin() -> String? {
        guard let d = DeviceEye.camera(which), let i = try? AVCaptureDeviceInput(device: d) else { return "the camera cannot be used now" }
        let o = AVCaptureVideoDataOutput()
        o.videoSettings = [kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32BGRA]
        o.alwaysDiscardsLateVideoFrames = true
        o.setSampleBufferDelegate(self, queue: work)
        session.automaticallyConfiguresApplicationAudioSession = false // the sound is its own matter
        session.beginConfiguration()
        guard session.canAddInput(i), session.canAddOutput(o) else {
            session.commitConfiguration()
            return "the camera cannot be used now"
        }
        session.addInput(i)
        session.addOutput(o)
        session.sessionPreset = session.canSetSessionPreset(.hd1280x720) ? .hd1280x720 : .high
        if let c = o.connection(with: .video) { // as it is right for a device that stands upright; the program turns it
            if c.isVideoOrientationSupported { c.videoOrientation = .portrait }
            if c.isVideoMirroringSupported {
                c.automaticallyAdjustsVideoMirroring = false
                c.isVideoMirrored = false
            }
        }
        session.commitConfiguration()
        session.startRunning()
        running = session.isRunning
        return running ? nil : "the camera does not start"
    }

    func close() {
        session.stopRunning()
        running = false
    }

    func captureOutput(_ output: AVCaptureOutput, didOutput sample: CMSampleBuffer, from connection: AVCaptureConnection) {
        guard let b = CMSampleBufferGetImageBuffer(sample) else { return }
        here.lock()
        last = b
        seen += 1
        here.broadcast()
        here.unlock()
    }

    private static func pixels(_ b: CVPixelBuffer) -> Look? {
        CVPixelBufferLockBaseAddress(b, .readOnly)
        defer { CVPixelBufferUnlockBaseAddress(b, .readOnly) }
        guard let from = CVPixelBufferGetBaseAddress(b) else { return nil }
        let w = CVPixelBufferGetWidth(b), h = CVPixelBufferGetHeight(b)
        var out = Data(count: 4 * w * h)
        let ok = out.withUnsafeMutableBytes { to -> Bool in
            var a = vImage_Buffer(data: from, height: vImagePixelCount(h), width: vImagePixelCount(w), rowBytes: CVPixelBufferGetBytesPerRow(b))
            var z = vImage_Buffer(data: to.baseAddress, height: vImagePixelCount(h), width: vImagePixelCount(w), rowBytes: 4 * w)
            return vImagePermuteChannels_ARGB8888(&a, &z, [2, 1, 0, 3], vImage_Flags(kvImageNoFlags)) == kvImageNoError
        }
        return ok ? .picture(w, h, out) : nil
    }
}
