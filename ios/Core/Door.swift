import Foundation

/// What the device can do, for the program.
protocol Hardware: AnyObject {
    /// Who it is and what it has.
    func hello() -> [String: Any]
    /// How everything stands, in one piece.
    func standing() -> [String: Any]
    /// Something the program wants. It comes on a thread of its own.
    func told(_ what: [String: Any])
    /// Plays 20 ms, waits for the room to do so, and gives when they begin to be heard.
    func play(_ piece: [Int16]) -> Int64
    /// Hears 20 ms, without which it waits as long, and gives when the last of them was in the air.
    func hear(_ piece: inout [Int16]) -> Int64
    /// One of its cameras: front or back.
    func eye(_ which: String) -> Eye
    /// The video at an address, in pictures of a size.
    func film(_ url: URL, _ w: Int, _ h: Int) -> Film
}

/// What a camera sees, in pixels of red, green, blue and one that means nothing; or why it sees nothing.
enum Look {
    case picture(Int, Int, Data)
    case no(String)
}

protocol Eye: AnyObject {
    func look() -> Look
    func close()
}

protocol Film: AnyObject {
    /// Waits a second at most for the next picture. An empty one says there is none yet, and nil that it is over.
    func next() -> Data?
    func close()
}

/// Where the program comes in with its lines. What is said on them is written down in
/// internal/hw/helper/helper.go.
final class Door {
    static let version = 1
    static let playing = 960, hearing = 320 // the frames of 20 ms

    let canvas = Canvas()
    weak var hardware: Hardware?
    private let says = DispatchQueue(label: "igor.says")
    private var line: Int32 = -1 // to say something on; only `says` touches it
    private var door: Int32 = -1

    /// Lets the program in at a path, and nobody anywhere else any more.
    func open(_ path: String) -> Bool {
        close()
        let fd = line_listen(path)
        guard fd >= 0 else { return false }
        door = fd
        thread("door") { [weak self] in
            while true {
                let c = line_accept(fd)
                guard c >= 0 else { return }
                thread("line") {
                    self?.answer(c)
                    says(c, self)
                }
            }
        }
        func says(_ c: Int32, _ d: Door?) {
            // Nobody may write to a number that is another line's by then.
            d?.says.sync { if d?.line == c { d?.line = -1 } }
            line_close(c)
        }
        return true
    }

    func close() {
        guard door >= 0 else { return }
        line_end(door)
        line_close(door)
        door = -1
    }

    /// Says something to the program, if it is there.
    func say(_ key: String, _ value: Any) { says.async { self.write([key: value]) } }

    private func write(_ o: [String: Any]) {
        guard line >= 0, JSONSerialization.isValidJSONObject(o), var b = try? JSONSerialization.data(withJSONObject: o) else { return }
        b.append(10)
        if !b.withUnsafeBytes({ line_put(line, $0.baseAddress, b.count) }) {
            line_end(line)
            line = -1
        }
    }

    private func answer(_ c: Int32) {
        var name: [UInt8] = [], one: UInt8 = 0
        while true {
            guard line_fill(c, &one, 1), name.count < 20 else { return }
            if one == 10 { break }
            name.append(one)
        }
        guard let hardware else { return }
        switch String(decoding: name, as: UTF8.self) {
        case "talk": talk(c, hardware)
        case "lines": canvas.serve(c)
        case "speaker":
            var piece = [Int16](repeating: 0, count: 2 * Door.playing)
            while line_fill(c, &piece, 4 * Door.playing) {
                var at = hardware.play(piece).littleEndian
                guard line_put(c, &at, 8) else { return }
            }
        case "mic":
            var piece = [Int16](repeating: 0, count: Door.hearing)
            while true {
                var at = hardware.hear(&piece).littleEndian
                guard line_put(c, &at, 8), line_put(c, piece, 2 * Door.hearing) else { return }
            }
        case "camera": look(c, hardware)
        case "video": show(c, hardware)
        default: break
        }
    }

    /// The line of JSON that says what is wanted.
    private func asked(_ c: Int32) -> [String: Any]? {
        var b = Data(), one: UInt8 = 0
        while line_fill(c, &one, 1), b.count < 8192 {
            if one == 10 { return (try? JSONSerialization.jsonObject(with: b)) as? [String: Any] }
            b.append(one)
        }
        return nil
    }

    private func look(_ c: Int32, _ hardware: Hardware) {
        guard let which = asked(c)?["which"] as? String else { return }
        let eye = hardware.eye(which)
        defer { eye.close() }
        var one: UInt8 = 0
        while line_fill(c, &one, 1) {
            var w = 0, h = 0, b = Data()
            switch eye.look() {
            case let .picture(x, y, pix): (w, h, b) = (x, y, pix)
            case let .no(why): (h, b) = (why.utf8.count, Data(why.utf8))
            }
            let n = [UInt32(w).littleEndian, UInt32(h).littleEndian]
            guard line_put(c, n, 8), b.withUnsafeBytes({ line_put(c, $0.baseAddress, b.count) }) else { return }
        }
    }

    private func show(_ c: Int32, _ hardware: Hardware) {
        guard let a = asked(c), let s = a["url"] as? String, let url = URL(string: s), let w = a["w"] as? Int, let h = a["h"] as? Int, w > 0, h > 0, w * h <= 1 << 23 else { return }
        let film = hardware.film(url, w, h)
        defer { film.close() }
        while let b = film.next() {
            if b.isEmpty {
                if line_over(c) { return }
            } else if b.count != 4 * w * h || !b.withUnsafeBytes({ line_put(c, $0.baseAddress, b.count) }) {
                return
            }
        }
    }

    private func talk(_ c: Int32, _ hardware: Hardware) {
        let hello = hardware.hello()
        if let s = hello["screen"] as? [Int], s.count == 2 { canvas.pixels = s[0] * s[1] }
        says.sync {
            line = c
            write(hello)
            write(hardware.standing())
        }
        var had = Data(), some = [UInt8](repeating: 0, count: 4096)
        while true {
            let k = line_some(c, &some, some.count)
            guard k > 0 else { return }
            had.append(contentsOf: some[..<k])
            while let end = had.firstIndex(of: 10) {
                if let o = (try? JSONSerialization.jsonObject(with: had[had.startIndex..<end])) as? [String: Any] { hardware.told(o) }
                had = Data(had[(end + 1)...])
            }
        }
    }
}

/// Writes a line down for people who look for a mistake.
func note(_ s: String) { NSLog("%@", s) }

/// Runs something on a thread of its own, ahead of what can wait.
func thread(_ name: String, _ run: @escaping () -> Void) {
    let t = Thread(block: run)
    t.name = "igor." + name
    t.qualityOfService = .userInteractive
    t.start()
}
