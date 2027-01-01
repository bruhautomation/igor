import UIKit

/// The panel: the picture, and what fingers do on it.
final class PanelController: UIViewController {
    private static let longest = 1920.0 // more pixels than that only cost time

    private let demo: Bool
    private let glass = Glass(Igor.shared.door.canvas)
    private var fingers: [UITouch: Int] = [:]
    private var was: CGFloat? // the brightness of the screen before, which other apps get back
    private var wide = 0, high = 0

    init(demo: Bool) {
        self.demo = demo
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { nil }

    override var prefersStatusBarHidden: Bool { true }
    override var prefersHomeIndicatorAutoHidden: Bool { true }
    override var preferredScreenEdgesDeferringSystemGestures: UIRectEdge { .all }
    /// The program turns the picture itself, by how the device is held. Where the system turns the page all
    /// the same, as in a window on an iPad, that is taken into account.
    override var supportedInterfaceOrientations: UIInterfaceOrientationMask { .portrait }

    override func loadView() {
        view = UIView()
        view.backgroundColor = .black
        view.addSubview(glass)
        glass.isUserInteractionEnabled = false // the whole page takes the fingers
        view.isMultipleTouchEnabled = true
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        Igor.shared.panel = self
        Igor.shared.door.canvas.fresh = { [weak self] in DispatchQueue.main.async { self?.glass.draw() } }
        NotificationCenter.default.addObserver(self, selector: #selector(leaves), name: UIApplication.willResignActiveNotification, object: nil)
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        begin()
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        leaves()
        UIApplication.shared.isIdleTimerDisabled = false
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        glass.page = page * 90
        var room = view.bounds
        // A phone's glass has a hole and round corners at its ends. The panel lies between them.
        if traitCollection.userInterfaceIdiom == .phone { room = room.inset(by: view.safeAreaInsets) }
        if wide > 0 { // it keeps its shape in a window of another
            let turned = page % 2 == 1, w = CGFloat(turned ? high : wide), h = CGFloat(turned ? wide : high), k = min(room.width / w, room.height / h)
            let size = CGSize(width: w * k, height: h * k)
            // A difference of a pixel or two comes only from whole numbers.
            if room.width - size.width > 3 || room.height - size.height > 3 {
                room = CGRect(x: room.midX - size.width / 2, y: room.midY - size.height / 2, width: size.width, height: size.height)
            }
        }
        glass.frame = room
        glass.setNeedsLayout()
    }

    /// How many quarters the page is turned from upright, clockwise.
    private var page: Int {
        switch view.window?.windowScene?.interfaceOrientation {
        case .landscapeRight: return 1 // the top of the device is on the left
        case .portraitUpsideDown: return 2
        case .landscapeLeft: return 3
        default: return 0
        }
    }

    /// Has the program run, as large as there is room now.
    func begin() {
        guard let window = view.window else { return }
        view.layoutIfNeeded()
        if wide == 0 {
            let s = window.screen.nativeScale, w = glass.bounds.width * s, h = glass.bounds.height * s
            guard w > 0, h > 0 else { return }
            let k = min(1, PanelController.longest / max(w, h))
            // Both even, and the way the device is held upright.
            wide = Int(min(w, h) * k / 2) * 2
            high = Int(max(w, h) * k / 2) * 2
        }
        if was == nil { was = window.screen.brightness }
        UIApplication.shared.isIdleTimerDisabled = true
        Igor.shared.start(wide: wide, high: high, demo: demo)
        light()
    }

    /// Lights the screen as the program wants it. No app can turn it off: black and at its darkest is all there is.
    func light() {
        let i = Igor.shared
        if glass.dark == i.lit {
            glass.dark = !i.lit
            glass.draw()
        }
        guard was != nil, UIApplication.shared.applicationState == .active else { return }
        view.window?.screen.brightness = i.lit ? min(max(i.bright, 0), 1) : 0
    }

    @objc private func leaves() {
        if let was { view.window?.screen.brightness = was }
        was = nil
    }

    /// The app is in front again.
    func returns() {
        if was == nil { was = view.window?.screen.brightness }
        light()
        glass.draw()
    }

    /* fingers */

    override func touchesBegan(_ touches: Set<UITouch>, with event: UIEvent?) {
        for t in touches {
            fingers[t] = (0...).first { n in !fingers.values.contains(n) }
            say(t, 0)
        }
    }

    override func touchesMoved(_ touches: Set<UITouch>, with event: UIEvent?) { touches.forEach { say($0, 1) } }
    override func touchesEnded(_ touches: Set<UITouch>, with event: UIEvent?) { lift(touches, 2) }
    override func touchesCancelled(_ touches: Set<UITouch>, with event: UIEvent?) { lift(touches, 3) }

    private func lift(_ touches: Set<UITouch>, _ phase: Int) {
        for t in touches {
            say(t, phase)
            fingers[t] = nil
        }
    }

    /// Says where a finger is, on the panel as it was made and in the pixels that are drawn.
    private func say(_ t: UITouch, _ phase: Int) {
        guard let finger = fingers[t], wide > 0, glass.bounds.width > 0, glass.bounds.height > 0 else { return }
        let at = t.location(in: glass), x = at.x / glass.bounds.width, y = at.y / glass.bounds.height
        var px = x, py = y
        switch page {
        case 1: (px, py) = (1 - y, x)
        case 2: (px, py) = (1 - x, 1 - y)
        case 3: (px, py) = (y, 1 - x)
        default: break
        }
        Igor.shared.door.say("touch", [finger, phase, min(max(Int(px * CGFloat(wide)), 0), wide - 1), min(max(Int(py * CGFloat(high)), 0), high - 1), Int(Clock.of(seconds: t.timestamp))])
    }
}
