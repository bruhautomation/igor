import Foundation

/// The picture as the program drew it last, and what of it is not on the glass yet.
final class Canvas {
    /// While nobody sees it, that many seconds go by between two pictures.
    private static let unseen = 0.5

    /// Called when there is something new to show, on any thread.
    var fresh: (() -> Void)?
    /// How many the panel has. The program is told, and must keep to it.
    var pixels = 0

    private let lock = NSCondition()
    private var memory: UnsafeMutableRawPointer?
    private var w = 0, h = 0, turn = 0
    private var new = 0..<0 // the lines
    private var owed = false // the program waits for this one to be taken

    func serve(_ c: Int32) {
        let pixels = self.pixels
        guard pixels > 0, let m = calloc(pixels, 4) else { return }
        lock.lock()
        let old = memory
        memory = m
        (w, h, new, owed) = (0, 0, 0..<0, false)
        lock.unlock()
        free(old)

        var n = [UInt32](repeating: 0, count: 5), one: UInt8 = 1
        while line_fill(c, &n, 20) {
            let v = n.map { Int(UInt32(littleEndian: $0)) }
            guard v[0] > 0, v[1] > 0, v[0].multipliedReportingOverflow(by: v[1]) == (pixels, false), v[3] <= v[4], v[4] <= v[1] else { return }
            // Nobody reads these lines meanwhile: what is new is taken only once it is said to be.
            guard line_fill(c, m + 4 * v[0] * v[3], 4 * v[0] * (v[4] - v[3])) else { return }
            lock.lock()
            guard memory == m else { return lock.unlock() } // there is another line by now
            if v[0] != w || v[1] != h { new = 0..<v[1] } else if v[4] > v[3] { new = new.isEmpty ? v[3]..<v[4] : min(new.lowerBound, v[3])..<max(new.upperBound, v[4]) }
            (w, h, turn, owed) = (v[0], v[1], v[2], true)
            lock.unlock()
            fresh?()
            lock.lock()
            let until = Date(timeIntervalSinceNow: Canvas.unseen)
            while owed, memory == m, lock.wait(until: until) {}
            owed = false
            lock.unlock()
            guard line_put(c, &one, 1) else { return }
        }
    }

    /// Gives what is new to somebody who shows it, or all of it when they have nothing yet, and gives how far
    /// the picture is turned: nil when there is none. The program goes on after `done`.
    func take(all: Bool, _ put: (_ pix: UnsafeRawPointer, _ w: Int, _ h: Int, _ lines: Range<Int>) -> Void) -> Int? {
        lock.lock()
        defer { lock.unlock() }
        guard let memory, w > 0 else { return nil }
        let lines = all ? 0..<h : new
        put(memory, w, h, lines)
        new = 0..<0
        return turn
    }

    /// The last picture is on the glass, and nothing reads it any more.
    func done() {
        lock.lock()
        owed = false
        lock.broadcast()
        lock.unlock()
    }
}
