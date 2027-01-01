import AVFoundation
import CoreImage
import QuartzCore

/// A camera's live video, which Apple's own player decodes. Its pictures fill the size that is asked for.
final class LiveFilm: Film {
    private static let perSecond = 12.0

    private let w: Int, h: Int
    private let output = AVPlayerItemVideoOutput(pixelBufferAttributes: [kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32BGRA])
    private let painter = CIContext(options: [.cacheIntermediates: false, .workingColorSpace: NSNull()])
    private let lock = NSLock()
    private var over = false
    private var player: AVPlayer? // only on the main thread, as the two below
    private var watching: [NSKeyValueObservation] = [], ends: NSObjectProtocol?
    private var due = CACurrentMediaTime()

    init(_ url: URL, _ w: Int, _ h: Int) {
        (self.w, self.h) = (w, h)
        DispatchQueue.main.async { [self] in
            lock.lock()
            defer { lock.unlock() }
            guard !over else { return }
            let item = AVPlayerItem(url: url), p = AVPlayer(playerItem: item)
            item.add(output)
            p.isMuted = true
            p.allowsExternalPlayback = false
            p.preventsDisplaySleepDuringVideoPlayback = false
            watching = [item.observe(\.status) { [weak self] i, _ in
                guard i.status == .failed else { return }
                note("The live video stopped: \((i.error as NSError?)?.code ?? 0)") // not its address: that lets anybody watch
                self?.end()
            }]
            ends = NotificationCenter.default.addObserver(forName: .AVPlayerItemDidPlayToEndTime, object: item, queue: nil) { [weak self] _ in self?.end() }
            player = p
            p.play()
        }
    }

    private func end() {
        lock.lock()
        over = true
        lock.unlock()
    }

    func next() -> Data? {
        let until = CACurrentMediaTime() + 1
        due = max(due + 1 / LiveFilm.perSecond, CACurrentMediaTime())
        while true {
            lock.lock()
            let ended = over
            lock.unlock()
            if ended { return nil }
            let now = CACurrentMediaTime()
            if now >= due {
                let at = output.itemTime(forHostTime: now)
                if output.hasNewPixelBuffer(forItemTime: at), let b = output.copyPixelBuffer(forItemTime: at, itemTimeForDisplay: nil) { return fill(b) }
            }
            if now > until { return Data() }
            usleep(8000)
        }
    }

    private func fill(_ b: CVPixelBuffer) -> Data {
        autoreleasepool {
            let m = CIImage(cvPixelBuffer: b), k = max(CGFloat(w) / m.extent.width, CGFloat(h) / m.extent.height)
            let big = m.transformed(by: CGAffineTransform(scaleX: k, y: k), highQualityDownsample: false)
            let box = CGRect(x: ((big.extent.width - CGFloat(w)) / 2).rounded(.down), y: ((big.extent.height - CGFloat(h)) / 2).rounded(.down), width: CGFloat(w), height: CGFloat(h))
            var out = Data(count: 4 * w * h)
            out.withUnsafeMutableBytes { painter.render(big.clampedToExtent(), toBitmap: $0.baseAddress!, rowBytes: 4 * w, bounds: box, format: .RGBA8, colorSpace: nil) }
            return out
        }
    }

    func close() {
        end()
        DispatchQueue.main.async { [self] in
            watching = []
            if let ends { NotificationCenter.default.removeObserver(ends) }
            ends = nil
            player?.pause()
            player?.replaceCurrentItem(with: nil)
            player = nil
        }
    }
}

#if targetEnvironment(simulator)
extension LiveFilm {
    /// For the workflow that builds the app: plays the stream that IGOR_FILM names, and keeps a picture in IGOR_SHOT.
    static func tried() {
        let e = ProcessInfo.processInfo.environment
        guard let s = e["IGOR_FILM"], let url = URL(string: s), let to = e["IGOR_SHOT"] else { return }
        thread("try") {
            let f = LiveFilm(url, 320, 200), began = CACurrentMediaTime()
            var n = 0
            while n < 24, CACurrentMediaTime() - began < 40, let b = f.next() {
                guard !b.isEmpty else { continue }
                n += 1
                if n == 20 { try? b.write(to: URL(fileURLWithPath: to)) }
            }
            f.close()
            note("The live video gave \(n) pictures in \(Int(CACurrentMediaTime() - began)) s")
        }
    }
}
#endif
