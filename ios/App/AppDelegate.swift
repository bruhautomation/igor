import SwiftUI
import UIKit

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    func application(_ application: UIApplication, didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        signal(SIGPIPE, SIG_IGN)
        #if targetEnvironment(simulator)
        LiveFilm.tried()
        #endif
        return true
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    private var demo = false // it ends when it is left; the first page is there again then

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let w = UIWindow(windowScene: scene)
        window = w
        w.overrideUserInterfaceStyle = .dark
        // Its first page comes once, and again when it is asked for on the home screen.
        // Only the test in the simulator starts the app with "-demo YES".
        if UserDefaults.standard.bool(forKey: "demo") {
            show(panel: true, demo: true)
        } else {
            show(panel: UserDefaults.standard.bool(forKey: "met") && options.shortcutItem == nil)
        }
        w.makeKeyAndVisible()
    }

    func windowScene(_ scene: UIWindowScene, performActionFor item: UIApplicationShortcutItem, completionHandler: @escaping (Bool) -> Void) {
        show(panel: false)
        completionHandler(true)
    }

    private func show(panel: Bool, demo: Bool = false) {
        self.demo = demo
        if panel {
            window?.rootViewController = PanelController(demo: demo)
            return
        }
        Igor.shared.stop()
        window?.rootViewController = UIHostingController(rootView: FirstPage { [weak self] demo in
            if !demo { UserDefaults.standard.set(true, forKey: "met") }
            self?.show(panel: true, demo: demo)
        })
    }

    func sceneWillEnterForeground(_ scene: UIScene) { (window?.rootViewController as? PanelController)?.begin() }
    func sceneDidBecomeActive(_ scene: UIScene) { Igor.shared.front() }
    /// Apple stops an app soon after it has left the front, wherever it is by then. So it ends in good order.
    func sceneDidEnterBackground(_ scene: UIScene) {
        if demo { show(panel: false) } else { Igor.shared.stop() }
    }
}
