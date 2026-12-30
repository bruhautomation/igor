import AVFoundation

/// The speaker and the microphone, each with the time at which a sound is in the air.
final class Sound {
    private static let rate = 48000.0
    private static let ahead = UInt32(4 * Door.playing) // so much may wait to be played
    private static let least = 20 * 50 // pieces without any sound, after which the microphone is opened anew

    /// Something people may want to know has changed.
    var changed: (() -> Void)?

    private let work = DispatchQueue(label: "igor.sound") // everything about the engine
    private let out = ring_make(16384, 2)!, heard = ring_make(65536, 1)!
    private var engine: AVAudioEngine?
    private var later = DispatchTime.now() // before this the microphone is not tried again
    private var wanted = false, watch: DispatchSourceTimer?, watching: [NSObjectProtocol] = []

    private let lock = NSLock() // for these, which other threads read
    private var gain: Float = 0.36, inRate = 0.0, wrong: String?, off = UserDefaults.standard.bool(forKey: "muted")

    var muted: Bool { locked { off } }

    private func locked<T>(_ f: () -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return f()
    }

    static var allowed: Bool { AVAudioSession.sharedInstance().recordPermission == .granted }

    /// How the microphone is, for people.
    var state: String {
        if muted { return "Off" }
        if !Sound.allowed { return "Not allowed: Settings, OpenIgor" }
        return locked { wrong } ?? "Allowed"
    }

    func start() {
        work.async { [self] in
            wanted = true
            if watching.isEmpty {
                let to = NotificationCenter.default
                // Plugs, calls and other apps change what there is, and each of these ends the engine.
                for n in [AVAudioSession.interruptionNotification, AVAudioSession.mediaServicesWereResetNotification, .AVAudioEngineConfigurationChange] {
                    watching.append(to.addObserver(forName: n, object: nil, queue: nil) { [weak self] n in
                        if let e = n.object as? AVAudioEngine, e !== self?.engine { return }
                        self?.work.async { self?.again() }
                    })
                }
                let t = DispatchSource.makeTimerSource(queue: work)
                t.schedule(deadline: .now() + 3, repeating: 3)
                t.setEventHandler { [weak self] in self?.look() }
                t.resume()
                watch = t
            }
            again()
        }
    }

    func stop() {
        work.async { [self] in
            wanted = false
            watch?.cancel()
            watch = nil
            watching.forEach { NotificationCenter.default.removeObserver($0) }
            watching = []
            end()
            try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        }
    }

    /// Looks whether all is as it should be.
    func check() {
        work.async { [self] in
            later = .now()
            look()
        }
    }

    private func look() {
        guard wanted else { return }
        let hears = locked { inRate > 0 }
        if engine?.isRunning != true || hears != (Sound.allowed && !muted) && (hears || .now() >= later) { again() }
    }

    /// Turns the microphone off for good, or on again. While it is off, the orange dot is gone too.
    func mute(_ on: Bool) {
        UserDefaults.standard.set(on, forKey: "muted")
        guard locked({ () -> Bool in defer { off = on }; return off != on }) else { return }
        work.async { if self.wanted { self.again() } }
        changed?()
    }

    /// An app cannot set the device's volume. This is its share of it.
    func volume(_ v: Double) {
        let g = Float(min(max(v, 0), 1))
        locked { gain = g * g }
        work.async { [self] in engine?.mainMixerNode.outputVolume = locked { gain } }
    }

    private func end() {
        engine?.stop()
        engine = nil
        locked { inRate = 0 }
    }

    private func again() {
        end()
        guard wanted else { return }
        let hears = Sound.allowed && !muted
        var trouble: String?
        do {
            try build(hears: hears)
        } catch {
            note("The sound does not start: \(error)")
            trouble = "Something else has it"
            end()
            if hears { // then at least the speaker, which is not to stop for every new try
                later = .now() + 30
                do { try build(hears: false) } catch { end() }
            }
        }
        if locked({ () -> Bool in defer { wrong = trouble }; return wrong != trouble }) { changed?() }
    }

    private func build(hears: Bool) throws {
        let s = AVAudioSession.sharedInstance()
        try s.setCategory(hears ? .playAndRecord : .playback, mode: .default, options: hears ? [.mixWithOthers, .defaultToSpeaker, .allowBluetoothA2DP] : [.mixWithOthers])
        try s.setPreferredSampleRate(Sound.rate)
        try s.setPreferredIOBufferDuration(0.01)
        try s.setActive(true)

        let e = AVAudioEngine(), ahead = Clock.ahead, late = Int64(s.outputLatency * 1e9), early = Int64(s.inputLatency * 1e9)
        guard let stereo = AVAudioFormat(standardFormatWithSampleRate: Sound.rate, channels: 2) else { throw CocoaError(.featureUnsupported) }
        let source = AVAudioSourceNode(format: stereo) { [out] silent, at, frames, list in
            let b = UnsafeMutableAudioBufferListPointer(list)
            guard b.count == 2, let l = b[0].mData, let r = b[1].mData else { return noErr }
            let k = ring_play(out, l.assumingMemoryBound(to: Float.self), r.assumingMemoryBound(to: Float.self), frames, Clock.of(host: at.pointee.mHostTime, ahead: ahead) + late)
            if k == 0 { silent.pointee = true }
            return noErr
        }
        e.attach(source)
        e.connect(source, to: e.mainMixerNode, format: stereo)
        e.mainMixerNode.outputVolume = locked { gain }
        var hearing = 0.0
        if hears {
            let f = e.inputNode.outputFormat(forBus: 0)
            guard f.sampleRate > 0, f.channelCount > 0 else { throw CocoaError(.featureUnsupported) }
            hearing = f.sampleRate
            let sink = AVAudioSinkNode { [heard] at, frames, list in
                let b = UnsafeMutableAudioBufferListPointer(UnsafeMutablePointer(mutating: list))
                if b.count > 0, b[0].mNumberChannels == 1, let m = b[0].mData {
                    ring_hear(heard, m.assumingMemoryBound(to: Float.self), frames, Clock.of(host: at.pointee.mHostTime, ahead: ahead) - early)
                }
                return noErr
            }
            e.attach(sink)
            e.connect(e.inputNode, to: sink, format: f)
        }
        e.prepare()
        try e.start()
        engine = e
        locked { inRate = hearing }
    }

    /* the lines of the program */

    func play(_ piece: [Int16]) -> Int64 {
        let began = igor_now()
        while ring_full(out) > Sound.ahead {
            // Nobody takes it: then it is over at the pace at which it would have been heard.
            if igor_now() - began > 200_000_000 { return igor_now() }
            usleep(2000)
        }
        let first = ring_put(out, piece, UInt32(Door.playing))
        return max(ring_when(out, first, Sound.rate), igor_now())
    }

    // Only the thread of the microphone's line uses these.
    private var turner: AVAudioConverter?, left: [Int16] = [], end16: Int64 = 0, next: Int64 = 0, none = 0, most = Sound.least

    func hear(_ piece: inout [Int16]) -> Int64 {
        while left.count < piece.count {
            let rate = locked { inRate }
            guard rate > 0 else {
                left = []
                turner = nil
                return nothing(&piece)
            }
            if turner?.inputFormat.sampleRate != rate {
                guard let from = AVAudioFormat(standardFormatWithSampleRate: rate, channels: 1), let to = AVAudioFormat(commonFormat: .pcmFormatInt16, sampleRate: 16000, channels: 1, interleaved: true) else { return nothing(&piece) }
                turner = AVAudioConverter(from: from, to: to)
                ring_drain(heard)
            }
            let n = UInt32(rate / 50)
            for _ in 0..<100 where ring_full(heard) < n { usleep(3000) }
            guard ring_full(heard) >= n, let turner, let got = AVAudioPCMBuffer(pcmFormat: turner.inputFormat, frameCapacity: n), let into = got.floatChannelData,
                  let less = AVAudioPCMBuffer(pcmFormat: turner.outputFormat, frameCapacity: 1024) else { return nothing(&piece) }
            let last = ring_take(heard, into[0], n)
            got.frameLength = n
            var given = false, error: NSError?
            turner.convert(to: less, error: &error) { _, status in
                status.pointee = given ? .noDataNow : .haveData
                defer { given = true }
                return given ? nil : got
            }
            if let error { note("The microphone's sound could not be converted: \(error)") }
            if let s = less.int16ChannelData { left.append(contentsOf: UnsafeBufferPointer(start: s[0], count: Int(less.frameLength))) }
            end16 = ring_when(heard, last, rate)
        }
        for i in piece.indices { piece[i] = left[i] }
        left.removeFirst(piece.count)
        silence(piece)
        next = igor_now()
        return min(end16 - Int64(left.count) * 1_000_000_000 / 16000, next)
    }

    private func nothing(_ piece: inout [Int16]) -> Int64 {
        next = max(next + 20_000_000, igor_now() - 100_000_000)
        let wait = next - igor_now()
        if wait > 0 { usleep(UInt32(wait / 1000)) }
        for i in piece.indices { piece[i] = 0 }
        return igor_now()
    }

    /// No room is without any sound. A microphone that says so is stuck, and one that is opened anew may hear again.
    private func silence(_ piece: [Int16]) {
        if piece.contains(where: { $0 != 0 }) {
            (none, most) = (0, Sound.least)
            return
        }
        none += 1
        guard none >= most else { return }
        (none, most) = (0, min(2 * most, 32 * Sound.least))
        work.async { self.again() }
    }
}
