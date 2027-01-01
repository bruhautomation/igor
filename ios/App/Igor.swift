import UIKit

/// The program and the hardware it is given. It runs while the panel is in front.
final class Igor: Hardware {
    static let shared = Igor()

    let door = Door()
    let sound = Sound()
    let senses = Senses()
    private let announcer = Announcer()
    private let program = DispatchQueue(label: "igor.program") // starting and stopping take a while
    private var runs = false
    private var size = [0, 0]
    /// What it wants of the screen.
    private(set) var lit = true
    private(set) var bright = 1.0
    weak var panel: PanelController?

    private init() {
        door.hardware = self
        sound.changed = { [weak self] in self?.senses.facts() }
        senses.say = { [weak self] key, value in self?.door.say(key, value) }
        senses.microphone = { [weak self] in self?.sound.state ?? "" }
    }

    /// Begins, for a panel of so many pixels, the way the device is held upright.
    func start(wide: Int, high: Int) {
        guard !runs, wide > 0, high > 0 else { return }
        runs = true
        size = [wide, high]
        lit = true
        senses.start()
        sound.start()
        program.async { [self] in
            guard door.open("igor") else { return note("There is no door for the program") }
            let files = FileManager.default
            guard let state = files.urls(for: .applicationSupportDirectory, in: .userDomainMask).first?.appendingPathComponent("state") else { return }
            try? files.createDirectory(at: state, withIntermediateDirectories: true)
            OpenIgorStart("igor", state.path, Bundle.main.bundlePath + "/models", TimeZone.current.identifier)
        }
    }

    func stop() {
        guard runs else { return }
        runs = false
        let app = UIApplication.shared
        var task = UIBackgroundTaskIdentifier.invalid
        task = app.beginBackgroundTask { app.endBackgroundTask(task) }
        program.async { [self] in
            OpenIgorStop()
            door.close()
            DispatchQueue.main.async { [self] in
                if !runs {
                    sound.stop()
                    senses.stop()
                    announcer.stop()
                }
                app.endBackgroundTask(task)
            }
        }
    }

    /// The app is in front again, or something was allowed.
    func front() {
        guard runs else { return }
        sound.check()
        senses.facts()
        panel?.returns()
    }

    static var said: String {
        guard let s = OpenIgorSaid() else { return "" }
        defer { OpenIgorFree(s) }
        return String(cString: s)
    }

    static var version: String { String(cString: OpenIgorVersion()) }

    /* what the program asks, on threads of its lines */

    func hello() -> [String: Any] {
        ["hello": Door.version, "id": "ios", "maker": "Apple", "model": senses.model, "short": senses.model.hasPrefix("iPhone") ? "iPhone" : "iPad", "screen": size,
         "has": senses.has + ["speaker", "mic", "announce", "video"] + DeviceEye.all, "edge": senses.edge, "buttons": [String]()]
    }

    func standing() -> [String: Any] { senses.standing.merging(["muted": sound.muted]) { $1 } }
    func play(_ piece: [Int16]) -> Int64 { sound.play(piece) }
    func hear(_ piece: inout [Int16]) -> Int64 { sound.hear(&piece) }
    func eye(_ which: String) -> Eye { DeviceEye(which) }
    func film(_ url: URL, _ w: Int, _ h: Int) -> Film { LiveFilm(url, w, h) }

    func told(_ what: [String: Any]) {
        if let on = what["mute"] as? Bool {
            sound.mute(on)
            door.say("muted", on)
        }
        if let v = what["volume"] as? Double { sound.volume(v) }
        DispatchQueue.main.async { [self] in
            if let v = what["backlight"] as? Double { bright = v }
            if let on = what["screen"] as? Bool { lit = on }
            if what["backlight"] != nil || what["screen"] != nil { panel?.light() }
            if let ms = what["buzz"] as? Int { senses.buzz(ms) }
            if let a = what["announce"] as? [String: Any], let type = a["type"] as? String, let name = a["name"] as? String {
                announcer.say(type: type, name: name, port: a["port"] as? Int ?? 0, text: a["text"] as? [String] ?? [])
            }
        }
    }
}
