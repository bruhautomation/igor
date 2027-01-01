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
    private var turn = 0 // counts its starts, so that a second try knows whether it is still wanted
    private var size = [0, 0]
    private var demo = false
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

    /// Begins, for a panel of so many pixels, the way the device is held upright; with a made-up house in a demo.
    func start(wide: Int, high: Int, demo: Bool) {
        guard !runs, wide > 0, high > 0 else { return }
        runs = true
        turn += 1
        size = [wide, high]
        self.demo = demo
        lit = true
        senses.start()
        sound.start()
        begin(turn)
    }

    /// Opens the door and lets the program in. Where that fails it tries again, or the panel would stay black.
    private func begin(_ mine: Int) {
        guard runs, turn == mine else { return }
        let demo = demo
        program.async { [self] in
            let files = FileManager.default
            let own = files.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
            let state = own.appendingPathComponent("state"), lines = own.appendingPathComponent("lines")
            for f in [state, lines] { try? files.createDirectory(at: f, withIntermediateDirectories: true) }
            // The path of a line may have a hundred letters at most, and that of the folder alone can have more: so it
            // is given from there. The folder is the app's own, as the system clears the temporary one when it likes.
            guard files.changeCurrentDirectoryPath(lines.path), door.open("igor") else {
                note("There is no door for the program: " + String(cString: strerror(errno)))
                return DispatchQueue.main.asyncAfter(deadline: .now() + 1) { self.begin(mine) }
            }
            IgorStart("igor", state.path, Bundle.main.bundlePath + "/models", TimeZone.current.identifier, demo ? 1 : 0)
        }
    }

    func stop() {
        guard runs else { return }
        runs = false
        let app = UIApplication.shared
        var task = UIBackgroundTaskIdentifier.invalid
        task = app.beginBackgroundTask { app.endBackgroundTask(task) }
        program.async { [self] in
            IgorStop()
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
        guard let s = IgorSaid() else { return "" }
        defer { IgorFree(s) }
        return String(cString: s)
    }

    static var version: String { String(cString: IgorVersion()) }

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
