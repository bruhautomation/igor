import AudioToolbox
import CoreMotion
import Network
import UIKit

/// What the device measures, and what its network is. It is said when it changes, and all of it at first.
/// Apple gives an app no light sensor, and of the battery only how full it is and whether it charges.
final class Senses {
    var say: ((String, Any) -> Void)?
    var microphone: (() -> String)?

    /// Such as iPad13,4.
    let model: String
    private(set) var has: [String] = []

    /// The screen's shorter side, in inches. Apple says how many pixels it has, and packs them in three ways.
    private(set) var edge = 0.0
    private static let minis: Set = ["iPad4,4", "iPad4,5", "iPad4,6", "iPad4,7", "iPad4,8", "iPad4,9", "iPad5,1", "iPad5,2", "iPad11,1", "iPad11,2", "iPad14,1", "iPad14,2", "iPad16,1", "iPad16,2"]

    private let lock = NSLock()
    private var last: [String: Any] = [:] // the newest of each, for a program that starts
    private let motion = CMMotionManager()
    private let slow = OperationQueue()
    private var paths: NWPathMonitor?
    private var watching: [NSObjectProtocol] = []

    init() {
        var u = utsname()
        uname(&u)
        let machine = withUnsafeBytes(of: &u.machine) { String(decoding: $0.prefix { $0 != 0 }, as: UTF8.self) }
        model = ProcessInfo.processInfo.environment["SIMULATOR_MODEL_IDENTIFIER"] ?? machine
    }

    var standing: [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        return last
    }

    private func now(_ key: String, _ value: Any) {
        lock.lock()
        last[key] = value
        lock.unlock()
        say?(key, value)
    }

    /// On the main thread, as is everything below that asks the device.
    func start() {
        stop()
        let d = UIDevice.current
        d.isBatteryMonitoringEnabled = true
        has = []
        let s = UIScreen.main, dense = d.userInterfaceIdiom == .pad ? (Senses.minis.contains(model) ? 326.0 : 264) : s.nativeScale > 2.5 ? 458 : 326
        edge = min(s.nativeBounds.width, s.nativeBounds.height) / dense
        if motion.isAccelerometerAvailable { has.append("motion") }
        if d.batteryLevel >= 0 { has.append("battery") }
        if d.userInterfaceIdiom == .phone { has.append("buzzer") }

        let to = NotificationCenter.default
        for n in [UIDevice.batteryLevelDidChangeNotification, UIDevice.batteryStateDidChangeNotification] {
            watching.append(to.addObserver(forName: n, object: nil, queue: .main) { [weak self] _ in self?.battery() })
        }
        watching.append(to.addObserver(forName: UIAccessibility.guidedAccessStatusDidChangeNotification, object: nil, queue: .main) { [weak self] _ in self?.facts() })
        battery()
        facts()

        motion.accelerometerUpdateInterval = 0.3
        if motion.isAccelerometerAvailable {
            motion.startAccelerometerUpdates(to: slow) { [weak self] a, _ in
                // Apple says where it falls to, and the program asks where it is held from.
                guard let a = a?.acceleration else { return }
                self?.now("pull", [a.x, a.y, a.z].map { (-$0 * 1000).rounded() / 1000 })
            }
        }
        let p = NWPathMonitor()
        p.pathUpdateHandler = { [weak self] _ in self?.net() }
        p.start(queue: .main)
        paths = p
        net()
    }

    func stop() {
        motion.stopAccelerometerUpdates()
        paths?.cancel()
        paths = nil
        watching.forEach { NotificationCenter.default.removeObserver($0) }
        watching = []
    }

    private func battery() {
        let d = UIDevice.current
        guard d.batteryLevel >= 0 else { return }
        now("battery", ["percent": Int((d.batteryLevel * 100).rounded()), "plugged": d.batteryState == .charging || d.batteryState == .full, "charging": d.batteryState == .charging] as [String: Any])
    }

    /// The addresses on the house's network. That of a phone's contract is none of its business.
    private func net() {
        var links: [String: [String]] = [:], first: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&first) == 0 else { return }
        defer { freeifaddrs(first) }
        var next = first
        while let i = next?.pointee {
            next = i.ifa_next
            guard let at = i.ifa_addr, at.pointee.sa_family == UInt8(AF_INET), i.ifa_flags & UInt32(IFF_UP) != 0 else { continue }
            let name = String(cString: i.ifa_name)
            guard name.hasPrefix("en") else { continue }
            var text = [CChar](repeating: 0, count: Int(NI_MAXHOST))
            guard getnameinfo(at, socklen_t(at.pointee.sa_len), &text, socklen_t(text.count), nil, 0, NI_NUMERICHOST) == 0 else { continue }
            links[name, default: []].append(String(cString: text))
        }
        now("net", ["links": links.sorted { $0.key < $1.key }.map { ["name": $0.key, "index": Int(if_nametoindex($0.key)), "ips": $0.value] as [String: Any] }, "names": [String]()] as [String: Any])
    }

    /// What the app has to say of itself, for the page about the device.
    func facts() {
        guard Thread.isMainThread else { return DispatchQueue.main.async { self.facts() } }
        let d = UIDevice.current
        now("facts", [[d.systemName, d.systemVersion], ["Microphone", microphone?() ?? ""], ["Stays in front", UIAccessibility.isGuidedAccessEnabled ? "Yes, with Guided Access" : "No: turn on Guided Access"]])
    }

    func buzz(_ ms: Int) {
        if ms > 200 { return AudioServicesPlaySystemSound(kSystemSoundID_Vibrate) }
        UIImpactFeedbackGenerator(style: ms < 10 ? .light : ms < 20 ? .medium : .heavy).impactOccurred()
    }
}
