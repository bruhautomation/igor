// A pretend iPad, to try the app's lines and the program as a library without a Mac: tools/ios-test.
import Foundation

final class Pretend: Hardware {
    let door = Door()
    let w = 1200, h = 1600
    var said: [String: Int] = [:], names: [String: Int] = [:], pieces = 0, late = 0, heard = 0, frames = 0, wrong: [String] = []
    let ring = ring_make(16384, 2)!
    let lock = NSLock()
    var next = igor_now()

    init() {
        door.hardware = self
        door.canvas.fresh = { [unowned self] in
            thread("glass") { self.draw() }
        }
        // the speaker asks for 10 ms every 10 ms, 30 ms before they are heard
        thread("speaker") { [ring] in
            var l = [Float](repeating: 0, count: 480), r = l, at = igor_now()
            while true {
                _ = ring_play(ring, &l, &r, 480, at + 30_000_000)
                at += 10_000_000
                usleep(UInt32(max(at - igor_now(), 0) / 1000))
            }
        }
    }

    var pix = Data()
    func draw() {
        let turn = door.canvas.take(all: pix.isEmpty) { p, w, h, lines in
            if pix.isEmpty { pix = Data(count: 4 * w * h) }
            pix.replaceSubrange(4 * w * lines.lowerBound..<4 * w * lines.upperBound, with: UnsafeRawBufferPointer(start: p + 4 * w * lines.lowerBound, count: 4 * w * lines.count))
        }
        if turn != 0 { wrong.append("turn \(String(describing: turn))") }
        frames += 1
        door.canvas.done()
    }

    func hello() -> [String: Any] {
        ["hello": Door.version, "id": "ios", "maker": "Apple", "model": "iPad0,0", "short": "iPad", "screen": [w, h], "has": ["motion", "battery", "mic", "speaker", "announce", "camera", "video"], "edge": 6.3, "buttons": [String]()]
    }
    func standing() -> [String: Any] {
        ["pull": [0.0, 1.0, 0.0], "battery": ["percent": 80, "plugged": true, "charging": false] as [String: Any], "muted": false,
         "net": ["links": [["name": "en0", "index": 2, "ips": ["192.0.2.9"]] as [String: Any]], "names": [String]()] as [String: Any], "facts": [["iPadOS", "0"]]]
    }
    var eyes: [PretendEye] = [], films: [PretendFilm] = []
    func eye(_ which: String) -> Eye { let e = PretendEye(which); eyes.append(e); return e }
    func film(_ url: URL, _ w: Int, _ h: Int) -> Film { let f = PretendFilm(url, w, h); films.append(f); return f }
    func told(_ what: [String: Any]) {
        lock.lock()
        for (k, v) in what {
            said[k, default: 0] += 1
            if k == "announce", let a = v as? [String: Any], let t = a["type"] as? String { names[t] = a["port"] as? Int }
        }
        lock.unlock()
        if let on = what["mute"] { door.say("muted", on) }
    }
    func play(_ piece: [Int16]) -> Int64 {
        while ring_full(ring) > 4 * 960 { usleep(2000) }
        let first = ring_put(ring, piece, 960), at = ring_when(ring, first, 48000)
        pieces += 1
        if at < igor_now() { late += 1 }
        return max(at, igor_now())
    }
    func hear(_ piece: inout [Int16]) -> Int64 {
        next = max(next + 20_000_000, igor_now() - 100_000_000)
        usleep(UInt32(max(next - igor_now(), 0) / 1000))
        for i in piece.indices { piece[i] = Int16.random(in: -300...300) }
        heard += 1
        return igor_now()
    }
}

final class PretendEye: Eye {
    let which: String
    var looks = 0, closed = false
    init(_ w: String) { which = w }
    func look() -> Look { looks += 1; return looks == 3 ? .no("dark") : .picture(3, 2, Data(repeating: UInt8(looks), count: 24)) }
    func close() { closed = true }
}

final class PretendFilm: Film {
    let url: URL, size: Int
    var n = 0, closed = false
    init(_ u: URL, _ w: Int, _ h: Int) { (url, size) = (u, 4 * w * h) }
    func next() -> Data? { n += 1; usleep(20000); return n == 1 || n > 4 ? Data() : Data(repeating: UInt8(n), count: size) }
    func close() { closed = true }
}

setvbuf(stdout, nil, _IOLBF, 0)
var failed = false
func check(_ what: String, _ is: Bool, _ more: Any = "") { print(`is` ? "ok   " : "FAIL ", what, more); if !`is` { failed = true } }

// The rings by themselves: a frame that comes too late follows after all that was asked for.
do {
    let r = ring_make(1024, 2)!, s = [Int16](repeating: 16384, count: 400)
    var a = [Float](repeating: 9, count: 300), b = a
    check("nothing is known at first", ring_when(r, 0, 1000) == 0)
    _ = ring_put(r, s, 200)
    check("what is there is played", ring_play(r, &a, &b, 300, 5_000_000_000) == 200 && a[199] == 0.5 && b[199] == 0.5 && a[200] == 0)
    check("times", ring_when(r, 100, 1000) == 5_100_000_000 && ring_when(r, 200, 1000) == 5_300_000_000)
    let m = ring_make(256, 1)!
    var c = [Float](repeating: 0, count: 100)
    for i in 0..<5 { // round the end of the ring
        ring_hear(m, (0..<100).map { Float(100 * i + $0) }, 100, Int64(i) * 100_000_000)
        check("heard \(i)", ring_take(m, &c, 100) == UInt64(100 * i + 100) && c[99] == Float(100 * i + 99) && ring_when(m, UInt64(100 * i + 99), 1000) == Int64(100 * i + 99) * 1_000_000)
    }
}

/// A line of the program's, from the other side.
func dial(_ path: String, _ words: String) -> Int32 {
    let fd = socket(AF_UNIX, Int32(SOCK_STREAM.rawValue), 0)
    var a = sockaddr_un()
    a.sun_family = sa_family_t(AF_UNIX)
    withUnsafeMutableBytes(of: &a.sun_path) { b in for (i, c) in path.utf8.enumerated() { b[i] = c } }
    let ok = withUnsafePointer(to: &a) { $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { connect(fd, $0, socklen_t(MemoryLayout<sockaddr_un>.size)) } }
    return ok == 0 && line_put(fd, words, words.utf8.count) ? fd : -1
}

let models = CommandLine.arguments[1], out = CommandLine.arguments[2]
signal(SIGPIPE, SIG_IGN)
_ = FileManager.default.changeCurrentDirectoryPath(out)
let p = Pretend()
do { // its camera and live video, without the program
    check("the door opens for a look", p.door.open("looks"))
    let c = dial("looks", "camera\n{\"which\":\"back\"}\n")
    var n = [UInt32](repeating: 9, count: 2), pix = [UInt8](repeating: 0, count: 24), one: UInt8 = 1
    for i in 1...2 { check("the camera's picture \(i)", line_put(c, &one, 1) && line_fill(c, &n, 8) && n == [3, 2] && line_fill(c, &pix, 24) && pix[23] == UInt8(i)) }
    check("why there is none", line_put(c, &one, 1) && line_fill(c, &n, 8) && n == [0, 4] && line_fill(c, &pix, 4) && String(decoding: pix[..<4], as: UTF8.self) == "dark")
    line_close(c)
    let v = dial("looks", "video\n{\"url\":\"http://192.0.2.1/a.m3u8\",\"w\":8,\"h\":4}\n")
    var frame = [UInt8](repeating: 0, count: 128)
    for i in 2...4 { check("a picture of the video", line_fill(v, &frame, 128) && frame[127] == UInt8(i)) }
    line_close(v)
    usleep(200_000)
    check("the camera is off after that", p.eyes.count == 1 && p.eyes[0].which == "back" && p.eyes[0].closed)
    check("the video ends with who looks at it", p.films.count == 1 && p.films[0].closed && p.films[0].url.path == "/a.m3u8")
}
for round in 0..<3 { // the last one is the demo
    check("the door opens", p.door.open("igor"))
    p.names = [:]
    let had = (p.frames, p.heard)
    IgorStart("igor", out + "/state", models, "Europe/Paris", round == 2 ? 1 : 0)
    sleep(4)
    check("round \(round): pictures", p.frames > had.0 + 2, p.frames - had.0)
    check("round \(round): the microphone keeps its pace", abs(p.heard - had.1 - 150) < 60, p.heard - had.1)
    check("round \(round): its name is said", p.names["_esphomelib._tcp"] == 6053 && p.names["_sendspin._tcp"] == 8928, p.names)
    if round == 0 {
        _ = p.pix.withUnsafeBytes { FileManager.default.createFile(atPath: out + "/picture.rgba", contents: Data($0)) }
        let before = p.frames
        func finger(_ phase: Int, _ y: Int) { p.door.say("touch", [0, phase, 600, y, Int(igor_now())]) }
        finger(0, 20); for i in 1...20 { usleep(12000); finger(1, 20 + 40 * i) }; finger(2, 820)
        sleep(1)
        check("a swipe draws", p.frames > before + 5, p.frames - before)
        _ = p.pix.withUnsafeBytes { FileManager.default.createFile(atPath: out + "/swiped.rgba", contents: Data($0)) }
    }
    if round == 2 { // the made-up house: both ways from the clock
        func swipe(_ from: Int, _ to: Int) {
            p.door.say("touch", [0, 0, from, 800, Int(igor_now())])
            for i in 1...20 { usleep(12000); p.door.say("touch", [0, 1, from + (to - from) * i / 20, 800, Int(igor_now())]) }
            p.door.say("touch", [0, 2, to, 800, Int(igor_now())])
            sleep(2)
        }
        func keep(_ name: String) -> Data {
            _ = FileManager.default.createFile(atPath: out + "/" + name + ".rgba", contents: p.pix)
            return p.pix
        }
        sleep(3)
        let clock = keep("demo")
        swipe(1000, 200)
        let next = keep("demo-left")
        swipe(200, 1000); swipe(200, 1000)
        let before = keep("demo-right")
        func differ(_ a: Data, _ b: Data) -> Int { zip(a, b).lazy.filter { $0 != $1 }.count * 100 / a.count }
        check("the demo's pages turn", differ(clock, next) > 10 || differ(clock, before) > 10, "\(differ(clock, next)) and \(differ(clock, before)) of 100")
    }
    let began = igor_now()
    IgorStop()
    check("round \(round): it stops", igor_now() - began < 2_500_000_000, "after \((igor_now() - began) / 1_000_000) ms")
    usleep(300_000)
    check("round \(round): its name is gone", p.names["_esphomelib._tcp"] == 0 && p.names["_sendspin._tcp"] == 0, p.names)
}
check("sound", p.pieces > 0 && p.late * 20 <= p.pieces, "\(p.pieces) pieces, \(p.late) late")
check("nothing odd", p.wrong.isEmpty, p.wrong)
print("told:", p.said.sorted { $0.key < $1.key })
exit(failed ? 1 : 0)
