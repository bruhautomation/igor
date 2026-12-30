import Foundation

/// Says on the network that the device is there, with Apple's own Bonjour: an app that sends such words itself
/// needs a permit from Apple. All of it on the main thread. The types it may say are in Info.plist.
final class Announcer: NSObject, NetServiceDelegate {
    private var all: [String: NetService] = [:]

    /// No port has it say so no more.
    func say(type: String, name: String, port: Int, text: [String]) {
        all.removeValue(forKey: type)?.stop()
        guard port > 0 else { return }
        let s = NetService(domain: "local.", type: type + ".", name: name, port: Int32(port))
        var words: [String: Data] = [:]
        for t in text {
            let w = t.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
            words[String(w[0])] = Data((w.count > 1 ? w[1] : "").utf8)
        }
        s.setTXTRecord(NetService.data(fromTXTRecord: words))
        s.delegate = self
        all[type] = s
        s.publish()
    }

    func stop() {
        all.values.forEach { $0.stop() }
        all = [:]
    }

    func netService(_ s: NetService, didNotPublish error: [String: NSNumber]) {
        note("The device could not say \(s.type) on the network: \(error)")
    }
}
